package services

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gin-cloud-storage/configs"

	"github.com/google/uuid"
)

// StorageService 存储服务，负责文件的物理存储操作
type StorageService struct {
	config *configs.Config
}

// NewStorageService 创建存储服务实例
func NewStorageService() *StorageService {
	return &StorageService{
		config: configs.GetConfig(),
	}
}

// Upload 保存文件到存储系统
// 该方法会确保目标目录存在，然后将源文件内容复制到指定路径
func (s *StorageService) Upload(src io.ReadCloser, filePath string) error {
	// 确保文件目录存在
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// 创建目标文件
	dst, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer dst.Close()

	// 复制文件内容
	_, err = io.Copy(dst, src)
	if err != nil {
		// 如果复制失败，删除已创建的文件
		os.Remove(filePath)
		return fmt.Errorf("failed to save file content: %w", err)
	}

	return nil
}

// DeleteFile 从存储系统中删除文件
// 如果文件不存在，视为删除成功
func (s *StorageService) DeleteFile(filePath string) error {
	err := os.Remove(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			// 文件不存在，视为删除成功
			return nil
		}
		return fmt.Errorf("failed to delete file: %w", err)
	}
	return nil
}

// GetFile 获取指定路径的文件
// 返回文件的读取流，调用方需要负责关闭文件
func (s *StorageService) GetFile(filePath string) (io.ReadCloser, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	return file, nil
}

// GenerateFilePath 为用户生成唯一的文件存储路径
// 使用UUID作为文件名，保留原始文件的扩展名
func (s *StorageService) GenerateFilePath(userID uint, filename string) string {
	// 使用UUID作为文件名，保留原始扩展名
	ext := filepath.Ext(filename)
	uuidFilename := fmt.Sprintf("%s%s", uuid.New().String(), ext)
	return filepath.Join(s.GetUserStoragePath(userID), uuidFilename)
}

// CreateUserStoragePath 创建用户存储目录
func (s *StorageService) CreateUserStorage(userID uint) error {
	return s.EnsureUserDirectory(userID)
}

// GetUserStoragePath 获取用户存储路径
func (s *StorageService) GetUserStoragePath(userID uint) string {
	return filepath.Join(s.config.Storage.UploadPath, fmt.Sprintf("user_%d", userID))
}

// EnsureUserDirectory 确保用户目录存在
// 创建用户存储目录如果不存在，包括所有必要的父目录
func (s *StorageService) EnsureUserDirectory(userID uint) error {
	userPath := s.GetUserStoragePath(userID)
	return os.MkdirAll(userPath, os.ModePerm)
}

// DeleteUserStorage 删除用户存储目录
// 移除用户的整个存储目录及其包含的所有文件
func (s *StorageService) DeleteUserStorage(userID uint) error {
	userPath := s.GetUserStoragePath(userID)
	return os.RemoveAll(userPath)
}

// GetUserDirectoryInfo 获取用户目录信息
// 返回用户存储目录的路径，并检查目录是否存在
func (s *StorageService) GetUserDirectoryInfo(userID uint) (string, error) {
	userPath := s.GetUserStoragePath(userID)

	// 检查目录是否存在
	if _, err := os.Stat(userPath); os.IsNotExist(err) {
		return userPath, fmt.Errorf("user directory does not exist: %s", userPath)
	}

	return userPath, nil
}
