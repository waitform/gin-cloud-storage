package models

import (
	"gorm.io/gorm"
)

type File struct {
	gorm.Model
	Name     string `gorm:"not null" json:"name"`
	Path     string `gorm:"not null" json:"path"`
	FolderID uint   `gorm:"not null" json:"folder_id"`
	Folder   Folder `gorm:"foreignKey:FolderID" json:"folder"`
	UserID   uint   `gorm:"not null" json:"user_id"`
	User     User   `gorm:"foreignKey:UserID" json:"user"`
	Size     int64  `json:"size"`
	MD5      string `gorm:"size:32;index" json:"md5"`
}

// CreateFile 创建文件记录
func CreateFile(db *gorm.DB, file *File) error {
	return db.Create(file).Error
}

// GetFileByMD5 根据MD5值获取文件（用于秒传功能）
func GetFileByMD5(db *gorm.DB, md5 string) (*File, error) {
	var file File
	err := db.Where("md5 = ?", md5).First(&file).Error
	// 如果找不到匹配的文件，返回gorm.ErrRecordNotFound错误
	return &file, err
}

// GetFileByID 根据ID获取文件
func GetFileByID(db *gorm.DB, id uint) (*File, error) {
	var file File
	err := db.First(&file, id).Error
	return &file, err
}

// GetFilesByFolderID 根据文件夹ID获取文件
func GetFilesByFolderID(db *gorm.DB, folderID uint) ([]File, error) {
	var files []File
	err := db.Where("folder_id = ?", folderID).Find(&files).Error
	return files, err
}

// GetFileByIDAndUser 根据ID和用户ID获取文件（确保用户只能访问自己的文件）
func GetFileByIDAndUser(db *gorm.DB, id uint, userID uint) (*File, error) {
	var file File
	err := db.Where("id = ? AND user_id = ?", id, userID).First(&file).Error
	return &file, err
}

// GetFileByMD5AndUser 根据MD5值和用户ID获取文件（确保用户只能访问自己的文件）
func GetFileByMD5AndUser(db *gorm.DB, md5 string, userID uint) (*File, error) {
	var file File
	err := db.Where("md5 = ? AND user_id = ?", md5, userID).First(&file).Error
	return &file, err
}

// DeleteFile 删除文件记录
func DeleteFile(db *gorm.DB, fileID uint) error {
	return db.Delete(&File{}, fileID).Error
}
