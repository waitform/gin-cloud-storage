package models

import (
	"time"

	"gorm.io/gorm"
)

// Share 文件分享模型
type Share struct {
	gorm.Model
	FileID     uint       `gorm:"not null" json:"file_id"`
	File       File       `gorm:"foreignKey:FileID" json:"-"` // 用于预加载，但不直接序列化到JSON
	UserID     uint       `gorm:"not null" json:"-"`
	User       User       `gorm:"foreignKey:UserID" json:"-"`
	Token      string     `gorm:"not null;uniqueIndex;size:255" json:"token"`
	Password   string     `gorm:"size:255" json:"-"` // 不在JSON中暴露密码
	MaxVisits  *uint      `json:"max_visits"`
	VisitCount uint       `gorm:"default:0" json:"visit_count"`
	ExpireAt   *time.Time `json:"expire_at"`
	IsActive   bool       `gorm:"default:true" json:"is_active"`
}

// CreateShare 创建分享记录
func CreateShare(db *gorm.DB, share *Share) error {
	return db.Create(share).Error
}

// GetShareByToken 根据Token获取分享记录
func GetShareByToken(db *gorm.DB, token string) (*Share, error) {
	var share Share
	err := db.Where("token = ? AND is_active = ?", token, true).Preload("File").Preload("User").First(&share).Error
	return &share, err
}

// GetShareByID 根据ID获取分享记录（包括已失效的）
func GetShareByID(db *gorm.DB, id uint) (*Share, error) {
	var share Share
	err := db.Unscoped().Preload("File").First(&share, id).Error
	return &share, err
}

// GetSharesByUserID 根据用户ID获取分享记录列表
func GetSharesByUserID(db *gorm.DB, userID uint) ([]Share, error) {
	var shares []Share
	err := db.Preload("File").Where("user_id = ?", userID).Find(&shares).Error
	return shares, err
}

// UpdateShare 更新分享记录
func UpdateShare(db *gorm.DB, share *Share) error {
	return db.Save(share).Error
}

// DeleteShare 删除分享记录
func DeleteShare(db *gorm.DB, id uint) error {
	return db.Delete(&Share{}, id).Error
}

// IsExpired 检查分享是否已过期
func (s *Share) IsExpired() bool {
	if s.ExpireAt == nil {
		return false // 永不过期
	}
	return time.Now().After(*s.ExpireAt)
}

// HasReachedMaxVisits 检查是否达到最大访问次数
func (s *Share) HasReachedMaxVisits() bool {
	if s.MaxVisits == nil {
		return false // 无访问次数限制
	}
	return s.VisitCount >= *s.MaxVisits
}

// IncrementVisitCount 增加访问次数
func (s *Share) IncrementVisitCount(db *gorm.DB) error {
	s.VisitCount++
	return db.Save(s).Error
}

// ValidatePassword 验证密码是否正确
func (s *Share) ValidatePassword(password string) bool {
	if s.Password == "" {
		return true // 无密码保护
	}
	return s.Password == password
}
