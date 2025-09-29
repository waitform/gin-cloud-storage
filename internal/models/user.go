package models

import (
	"gorm.io/gorm"
)

type User struct {
	gorm.Model
	Username     string   `gorm:"uniqueIndex;not null;size:255" json:"username"`
	Password     string   `gorm:"not null" json:"password"`
	StorageQuota int64    `gorm:"default:1073741824" json:"storage_quota"` // 默认1GB配额
	StorageUsed  int64    `gorm:"default:0" json:"storage_used"`           // 已使用存储空间
	Files        []File   `gorm:"foreignKey:UserID" json:"files"`
	Folders      []Folder `gorm:"foreignKey:UserID" json:"folders"`
}

// CreateUser 创建用户
func CreateUser(db *gorm.DB, user *User) error {
	return db.Create(user).Error
}

// GetUserByID 根据ID获取用户
func GetUserByID(db *gorm.DB, id uint) (*User, error) {
	var user User
	err := db.First(&user, id).Error
	return &user, err
}

// GetUserByUsername 根据用户名获取用户
func GetUserByUsername(db *gorm.DB, username string) (*User, error) {
	var user User
	err := db.Where("username = ?", username).First(&user).Error
	return &user, err
}

// UpdateStorageUsed 更新用户已使用存储空间
func UpdateStorageUsed(db *gorm.DB, userID uint, size int64) error {
	return db.Model(&User{}).Where("id = ?", userID).Update("storage_used", gorm.Expr("storage_used + ?", size)).Error
}

// HasEnoughStorage 检查用户是否有足够的存储空间
func HasEnoughStorage(db *gorm.DB, userID uint, fileSize int64) (bool, error) {
	var user User
	err := db.Select("storage_quota", "storage_used").Where("id = ?", userID).First(&user).Error
	if err != nil {
		return false, err
	}

	return (user.StorageUsed + fileSize) <= user.StorageQuota, nil
}

// GetUserStorageInfo 获取用户存储信息 (配额和已使用量)
func GetUserStorageInfo(db *gorm.DB, userID uint) (int64, int64, error) {
	var user User
	err := db.Select("storage_quota", "storage_used").Where("id = ?", userID).First(&user).Error
	if err != nil {
		return 0, 0, err
	}
	
	return user.StorageQuota, user.StorageUsed, nil
}
