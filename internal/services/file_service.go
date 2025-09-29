package services

import (
	"crypto/md5"
	"fmt"
	"io"
	"mime/multipart"
	"os"

	"gorm.io/gorm"

	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/utils"
)

type FileService struct {
	Db             *gorm.DB
	storageService StorageInterface
}

// StorageInterface 存储服务接口
type StorageInterface interface {
	// Upload 上传文件到指定路径
	Upload(src io.ReadCloser, filePath string) error

	// DeleteFile 删除指定路径的文件
	DeleteFile(filePath string) error

	// GetFile 获取指定路径的文件
	GetFile(filePath string) (io.ReadCloser, error)

	// GenerateFilePath 为用户生成唯一的文件存储路径
	GenerateFilePath(userID uint, filename string) string
}

// NewFileService 创建文件服务实例
func NewFileService(db *gorm.DB, storageService StorageInterface) *FileService {
	return &FileService{Db: db, storageService: storageService}
}

// UploadFile 上传文件并创建记录
func (s *FileService) UploadFile(
	src io.ReadCloser,
	filename string,
	filesize int64,
	folderID, userID uint,
) (*models.File, error) {
	//确保文件流关闭
	defer src.Close()
	// 1. 检查存储空间
	hasEnough, err := models.HasEnoughStorage(s.Db, userID, filesize)
	if err != nil {
		return nil, err
	}
	if !hasEnough {
		return nil, fmt.Errorf("insufficient storage space")
	}

	// 2. 保存文件到存储系统
	//获取文件路径
	filePath := s.storageService.GenerateFilePath(userID, filename)
	//上传到对应路径
	err = s.storageService.Upload(src, filePath)
	if err != nil {
		return nil, err
	}

	// 3. 创建文件记录
	fileModel := &models.File{
		Name:     filename,
		Path:     filePath,
		FolderID: folderID,
		UserID:   userID,
		Size:     filesize,
	}

	err = s.Db.Transaction(func(tx *gorm.DB) error {
		if err := models.CreateFile(tx, fileModel); err != nil {
			return err
		}
		if err := models.UpdateStorageUsed(tx, userID, filesize); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		os.Remove(filePath) // 数据库失败时清理文件
		return nil, err
	}

	utils.Info("File uploaded successfully, ID: %d, Name: %s", fileModel.ID, fileModel.Name)
	return fileModel, nil
}

// UploadFileWithQuickTransfer 上传文件并支持秒传功能
func (s *FileService) UploadFileWithQuickTransfer(
	file *multipart.FileHeader,
	folderID, userID uint,
	md5String string,
) (*models.File, error) {
	// 1. 如果提供了MD5值，先检查是否可以秒传
	if md5String != "" {
		existingFile, err := models.GetFileByMD5AndUser(s.Db, md5String, userID)
		if err == nil && existingFile != nil {
			utils.Info("File with MD5 %s already exists, using quick transfer", md5String)
			// 文件已存在，创建关联记录
			newFile := &models.File{
				Name:     file.Filename,
				Path:     existingFile.Path,
				FolderID: folderID,
				UserID:   userID,
				Size:     existingFile.Size,
				MD5:      md5String,
			}

			err = s.Db.Transaction(func(tx *gorm.DB) error {
				if err := models.CreateFile(tx, newFile); err != nil {
					return err
				}
				if err := models.UpdateStorageUsed(tx, userID, existingFile.Size); err != nil {
					return err
				}
				return nil
			})
			if err != nil {
				return nil, err
			}

			return newFile, nil
		}
	}

	// 2. 正常上传文件
	src, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer src.Close()

	return s.UploadFile(src, file.Filename, file.Size, folderID, userID)
}

// UploadFileWithMD5 上传文件并计算MD5值，支持秒传功能
func (s *FileService) UploadFileWithMD5(
	src io.ReadCloser,
	filename string,
	filesize int64,
	folderID, userID uint,
	md5String string,
) (*models.File, error) {
	// 1. 检查存储空间
	hasEnough, err := models.HasEnoughStorage(s.Db, userID, filesize)
	if err != nil {
		return nil, err
	}
	if !hasEnough {
		return nil, fmt.Errorf("insufficient storage space")
	}

	// 2. 如果提供了MD5值，先检查是否可以秒传
	if md5String != "" {
		existingFile, err := s.GetFileByMD5(md5String)
		if err == nil && existingFile != nil && existingFile.ID != 0 {
			// 文件已存在，创建秒传记录
			newFile := &models.File{
				Name:     filename,
				Path:     existingFile.Path, // 复用已有文件路径
				FolderID: folderID,
				UserID:   userID,
				Size:     existingFile.Size,
				MD5:      md5String,
			}

			err = s.CreateFile(newFile)
			if err != nil {
				return nil, err
			}

			utils.Info("Quick upload successful for file %s with MD5 %s", filename, md5String)
			return newFile, nil
		}
	}

	// 3. 创建一个包装器来计算MD5
	md5Hash := md5.New()
	// 创建一个多写入器，同时写入MD5计算器和缓冲区
	teeReader := io.TeeReader(src, md5Hash)

	// 4. 保存文件到存储系统
	filePath := s.storageService.GenerateFilePath(userID, filename)
	// 上传到对应路径，注意这里需要包装teeReader为ReadCloser
	err = s.storageService.Upload(io.NopCloser(teeReader), filePath)
	if err != nil {
		return nil, err
	}

	// 5. 计算MD5值
	calculatedMD5 := fmt.Sprintf("%x", md5Hash.Sum(nil))

	// 6. 再次检查是否可以秒传（在上传过程中可能已经存在相同文件）
	if calculatedMD5 != "" && (md5String == "" || md5String != calculatedMD5) {
		existingFile, err := s.GetFileByMD5(calculatedMD5)
		if err == nil && existingFile != nil && existingFile.ID != 0 {
			// 文件已存在，删除刚刚上传的文件，复用已存在的文件
			s.storageService.DeleteFile(filePath)

			// 创建秒传记录
			newFile := &models.File{
				Name:     filename,
				Path:     existingFile.Path, // 复用已有文件路径
				FolderID: folderID,
				UserID:   userID,
				Size:     existingFile.Size,
				MD5:      calculatedMD5,
			}

			err = s.CreateFile(newFile)
			if err != nil {
				return nil, err
			}

			utils.Info("Quick upload successful for file %s with MD5 %s", filename, calculatedMD5)
			return newFile, nil
		}
	}

	// 7. 创建新的文件记录
	fileModel := &models.File{
		Name:     filename,
		Path:     filePath,
		FolderID: folderID,
		UserID:   userID,
		Size:     filesize,
		MD5:      calculatedMD5,
	}

	err = s.Db.Transaction(func(tx *gorm.DB) error {
		if err := models.CreateFile(tx, fileModel); err != nil {
			return err
		}
		if err := models.UpdateStorageUsed(tx, userID, filesize); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		s.storageService.DeleteFile(filePath) // 数据库失败时清理文件
		return nil, err
	}

	utils.Info("File uploaded successfully, ID: %d, Name: %s", fileModel.ID, fileModel.Name)
	return fileModel, nil
}

// DeleteFile 删除文件
func (s *FileService) DeleteFile(fileID uint, userID uint) error {
	utils.Debug("Starting file deletion process for file ID %d, user %d", fileID, userID)

	// 获取文件信息
	file, err := s.GetFileByID(fileID, userID)
	if err != nil {
		utils.Error("Failed to get file by ID %d for user %d: %v", fileID, userID, err)
		return err
	}

	utils.Info("Preparing to delete file, ID: %d, Name: %s, Path: %s", file.ID, file.Name, file.Path)

	// 删除文件记录和磁盘文件
	return s.Db.Transaction(func(tx *gorm.DB) error {
		// 删除数据库记录
		if err := models.DeleteFile(tx, fileID); err != nil {
			utils.Error("Failed to delete file record from database: %v", err)
			return err
		}

		// 更新用户已使用存储空间
		if err := models.UpdateStorageUsed(tx, userID, -file.Size); err != nil {
			utils.Error("Failed to update user storage usage for user %d: %v", userID, err)
			return err
		}

		// 删除磁盘文件
		if err := s.storageService.DeleteFile(file.Path); err != nil {
			utils.Warn("Failed to delete file from storage: %s, error: %v", file.Path, err)
		} else {
			utils.Info("Successfully deleted file from storage: %s", file.Path)
		}

		utils.Info("File deletion transaction completed successfully")
		return nil
	})
}

// GetFileByID 根据ID获取文件记录
func (s *FileService) GetFileByID(fileID uint, userID uint) (*models.File, error) {
	utils.Debug("Getting file by ID %d for user %d", fileID, userID)

	file, err := models.GetFileByIDAndUser(s.Db, fileID, userID)
	if err != nil {
		utils.Error("Failed to get file by ID %d for user %d: %v", fileID, userID, err)
		return nil, err
	}

	utils.Info("File retrieved successfully, ID: %d, Name: %s", file.ID, file.Name)
	return file, nil
}

// GetUserStorageInfo 获取用户存储信息
func (s *FileService) GetUserStorageInfo(userID uint) (uint64, uint64, error) {
	utils.Debug("Getting storage info for user %d", userID)

	var user models.User
	err := s.Db.Select("storage_quota", "storage_used").Where("id = ?", userID).First(&user).Error
	if err != nil {
		utils.Error("Failed to get storage info for user %d: %v", userID, err)
		return 0, 0, err
	}

	utils.Info("Storage info retrieved for user %d - Quota: %d, Used: %d", userID, user.StorageQuota, user.StorageUsed)
	return uint64(user.StorageQuota), uint64(user.StorageUsed), nil
}

// 下载文件功能将在控制器中实现，因为需要返回文件流
func (s *FileService) DownloadFile(fileID uint, userID uint) (io.ReadCloser, string, error) {
	// 1. 获取文件记录
	file, err := s.GetFileByID(fileID, userID)
	if err != nil {
		return nil, "", err
	}

	// 2. 文件记录存在，准备打开文件
	filePath := file.Path
	src, err := s.storageService.GetFile(filePath)
	if err != nil {
		return nil, "", err
	}
	return src, file.Name, nil
}

// GetFileByMD5 根据MD5值获取文件（用于秒传功能）
func (s *FileService) GetFileByMD5(md5 string) (*models.File, error) {
	return models.GetFileByMD5(s.Db, md5)
}

// CreateFile 创建文件记录
func (s *FileService) CreateFile(file *models.File) error {
	return models.CreateFile(s.Db, file)
}

// 检查文件MD5
func (s *FileService) CheckFileMd5(md5 string) (*models.File, error) {
	file, err := models.GetFileByMD5(s.Db, md5)
	if err != nil {
		return nil, err
	}
	return file, nil
}
