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
}

// CreateFile 创建文件记录
func CreateFile(db *gorm.DB, file *File) error {
	return db.Create(file).Error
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

// DeleteFile 删除文件记录
func DeleteFile(db *gorm.DB, fileID uint) error {
	return db.Delete(&File{}, fileID).Error
}
