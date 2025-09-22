package services

import (
	"fmt"
	"os"
	"path/filepath"

	"gin-cloud-storage/configs"
)

// StorageService 存储服务
type StorageService struct {
	config *configs.Config
}

// NewStorageService 创建存储服务实例
func NewStorageService() *StorageService {
	return &StorageService{
		config: configs.GetConfig(),
	}
}

// GetUserStoragePath 获取用户存储路径
func (s *StorageService) GetUserStoragePath(userID uint) string {
	return filepath.Join(s.config.Storage.UploadPath, fmt.Sprintf("user_%d", userID))
}

// CreateUserStorage 创建用户存储目录
func (s *StorageService) CreateUserStorage(userID uint) error {
	userPath := s.GetUserStoragePath(userID)
	return os.MkdirAll(userPath, os.ModePerm)
}

// DeleteUserStorage 删除用户存储目录
func (s *StorageService) DeleteUserStorage(userID uint) error {
	userPath := s.GetUserStoragePath(userID)
	return os.RemoveAll(userPath)
}

// GetFilePath 获取文件完整路径
func (s *StorageService) GetFilePath(userID uint, filename string) string {
	return filepath.Join(s.GetUserStoragePath(userID), filename)
}

// EnsureUploadDirectory 确保上传目录存在
func (s *StorageService) EnsureUploadDirectory() error {
	return os.MkdirAll(s.config.Storage.UploadPath, os.ModePerm)
}

// EnsureUserDirectory 确保用户目录存在
func (s *StorageService) EnsureUserDirectory(userID uint) error {
	userPath := s.GetUserStoragePath(userID)
	return os.MkdirAll(userPath, os.ModePerm)
}

// GetUserDirectoryInfo 获取用户目录信息
func (s *StorageService) GetUserDirectoryInfo(userID uint) (string, error) {
	userPath := s.GetUserStoragePath(userID)

	// 检查目录是否存在
	if _, err := os.Stat(userPath); os.IsNotExist(err) {
		return userPath, fmt.Errorf("user directory does not exist: %s", userPath)
	}

	return userPath, nil
}
