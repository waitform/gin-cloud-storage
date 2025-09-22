package services

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/utils"
)

type FileService struct {
	db             *gorm.DB
	storageService *StorageService
}

func NewFileService(db *gorm.DB, storageService *StorageService) *FileService {
	return &FileService{db: db, storageService: storageService}
}

// UploadFile 上传文件
// UploadFile 保存文件并创建记录
func (s *FileService) UploadFile(
	src io.ReadCloser,
	filename string,
	filesize int64,
	folderID, userID uint,
) (*models.File, error) {
	//确保文件流关闭
	defer src.Close()
	// 1. 检查存储空间
	hasEnough, err := models.HasEnoughStorage(s.db, userID, filesize)
	if err != nil {
		return nil, err
	}
	if !hasEnough {
		return nil, fmt.Errorf("insufficient storage space")
	}

	// 2. 生成唯一文件名
	ext := filepath.Ext(filename)
	uuidFilename := fmt.Sprintf("%s%s", uuid.New().String(), ext)

	userDir := s.storageService.GetUserStoragePath(userID)

	// 4. 拷贝文件到目标路径
	dst := filepath.Join(userDir, uuidFilename)
	out, err := os.Create(dst)
	if err != nil {
		return nil, err
	}
	defer out.Close()

	if _, err = io.Copy(out, src); err != nil {
		return nil, err
	}

	// 5. 创建文件记录
	fileModel := &models.File{
		Name:     filename,
		Path:     dst,
		FolderID: folderID,
		UserID:   userID,
		Size:     filesize,
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := models.CreateFile(tx, fileModel); err != nil {
			return err
		}
		if err := models.UpdateStorageUsed(tx, userID, filesize); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		os.Remove(dst) // 数据库失败时清理文件
		return nil, err
	}

	return fileModel, nil
}

// DeleteFile 删除文件
func (s *FileService) DeleteFile(fileID uint, userID uint) error {
	utils.Debug("Starting file deletion process for file ID %d, user %d", fileID, userID)

	// 获取文件信息
	file, err := models.GetFileByIDAndUser(s.db, fileID, userID)
	if err != nil {
		utils.Error("Failed to get file by ID %d for user %d: %v", fileID, userID, err)
		return err
	}

	utils.Info("Preparing to delete file, ID: %d, Name: %s, Path: %s", file.ID, file.Name, file.Path)

	// 删除文件记录和磁盘文件
	return s.db.Transaction(func(tx *gorm.DB) error {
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
		if err := os.Remove(file.Path); err != nil {
			utils.Warn("Failed to delete file from disk: %s, error: %v", file.Path, err)
		} else {
			utils.Info("Successfully deleted file from disk: %s", file.Path)
		}

		utils.Info("File deletion transaction completed successfully")
		return nil
	})
}

// GetFileByID 根据ID获取文件记录
func (s *FileService) GetFileByID(fileID uint, userID uint) (*models.File, error) {
	utils.Debug("Getting file by ID %d for user %d", fileID, userID)

	file, err := models.GetFileByIDAndUser(s.db, fileID, userID)
	if err != nil {
		utils.Error("Failed to get file by ID %d for user %d: %v", fileID, userID, err)
		return nil, err
	}

	utils.Info("File retrieved successfully, ID: %d, Name: %s", file.ID, file.Name)
	return file, nil
}

// GetUserStorageInfo 获取用户存储信息
func (s *FileService) GetUserStorageInfo(userID uint) (quota, used int64, err error) {
	utils.Debug("Getting storage info for user %d", userID)

	var user models.User
	err = s.db.Select("storage_quota", "storage_used").Where("id = ?", userID).First(&user).Error
	if err != nil {
		utils.Error("Failed to get storage info for user %d: %v", userID, err)
		return 0, 0, err
	}

	utils.Info("Storage info retrieved for user %d - Quota: %d, Used: %d", userID, user.StorageQuota, user.StorageUsed)
	return user.StorageQuota, user.StorageUsed, nil
}

// 下载文件功能将在控制器中实现，因为需要返回文件流
func (s *FileService) DownloadFile(fileID uint, userID uint) (io.ReadCloser, string, error) {
	// 1. 获取文件记录
	file, err := s.GetFileByID(userID, fileID)
	if err != nil {
		return nil, "", err
	}

	// 2. 文件记录存在，准备打开文件
	filepath := file.Path
	src, err := os.Open(filepath)
	if err != nil {
		return nil, "", err
	}
	return src, file.Name, nil
}
