package models

import (
	"gorm.io/gorm"
)

type Folder struct {
	gorm.Model
	Name     string   `gorm:"not null" json:"name"`
	ParentID *uint    `json:"parent_id"`
	Parent   *Folder  `gorm:"foreignKey:ParentID" json:"parent"`
	UserID   uint     `gorm:"not null" json:"user_id"`
	User     User     `gorm:"foreignKey:UserID" json:"user"`
	Files    []File   `gorm:"foreignKey:FolderID" json:"files"`
	Children []Folder `gorm:"foreignKey:ParentID" json:"children"`
}

// CreateFolder 创建文件夹
func CreateFolder(db *gorm.DB, folder *Folder) error {
	return db.Create(folder).Error
}

// GetFolderByID 根据ID获取文件夹
func GetFolderByID(db *gorm.DB, id uint) (*Folder, error) {
	var folder Folder
	err := db.Preload("Children").Preload("Files").First(&folder, id).Error
	return &folder, err
}

// GetRootFolders 获取用户的根文件夹
func GetRootFolders(db *gorm.DB, userID uint) ([]*Folder, error) {
	var folders []Folder
	err := db.Where("user_id = ? AND parent_id IS NULL", userID).Preload("Children").Find(&folders).Error

	// 转换为指针数组
	folderPtrs := make([]*Folder, len(folders))
	for i := range folders {
		folderPtrs[i] = &folders[i]
	}

	return folderPtrs, err
}

// GetSubFolders 获取指定文件夹的子文件夹
func GetSubFolders(db *gorm.DB, parentID uint) ([]*Folder, error) {
	var folders []Folder
	err := db.Where("parent_id = ?", parentID).Find(&folders).Error

	// 转换为指针数组
	folderPtrs := make([]*Folder, len(folders))
	for i := range folders {
		folderPtrs[i] = &folders[i]
	}

	return folderPtrs, err
}

// GetFolderContents 获取文件夹内容（子文件夹和文件）
func GetFolderContents(db *gorm.DB, folderID uint, userID uint) ([]*Folder, []*File, error) {
	var folders []Folder
	var files []File

	// 获取子文件夹
	err := db.Where("parent_id = ? AND user_id = ?", folderID, userID).Find(&folders).Error
	if err != nil {
		return nil, nil, err
	}

	// 获取文件
	err = db.Where("folder_id = ? AND user_id = ?", folderID, userID).Find(&files).Error
	if err != nil {
		return nil, nil, err
	}

	// 转换为指针数组
	folderPtrs := make([]*Folder, len(folders))
	for i := range folders {
		folderPtrs[i] = &folders[i]
	}

	// 转换为指针数组
	filePtrs := make([]*File, len(files))
	for i := range files {
		filePtrs[i] = &files[i]
	}

	return folderPtrs, filePtrs, nil
}
