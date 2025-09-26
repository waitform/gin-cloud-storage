package models

import (
	"time"

	"gorm.io/gorm"
)

// UploadSession 上传会话模型
type UploadSession struct {
	gorm.Model
	UserID         uint      `gorm:"not null;index" json:"user_id"`           // 用户ID
	FileName       string    `gorm:"not null" json:"file_name"`               // 文件名
	FileSize       int64     `gorm:"not null" json:"file_size"`               // 文件总大小
	FileMD5        string    `gorm:"size:32;index" json:"file_md5"`           // 完整文件的MD5值
	ChunkSize      int64     `gorm:"not null" json:"chunk_size"`              // 分片大小
	ChunkCount     int       `gorm:"not null" json:"chunk_count"`             // 分片总数
	UploadedChunks int       `gorm:"default:0" json:"uploaded_chunks"`        // 已上传的分片数量
	Status         string    `gorm:"default:'uploading';index" json:"status"` // 会话状态: uploading/completed/failed/cancelled
	ExpiredAt      time.Time `gorm:"index" json:"expired_at"`                 // 过期时间
}

// CreateUploadSession 创建上传会话
func CreateUploadSession(db *gorm.DB, session *UploadSession) error {
	return db.Create(session).Error
}

// GetUploadSessionByID 根据ID获取上传会话
func GetUploadSessionByID(db *gorm.DB, id uint) (*UploadSession, error) {
	var session UploadSession
	err := db.First(&session, id).Error
	return &session, err
}

// GetUploadSessionByUserAndFileMD5 根据用户ID和文件MD5获取上传会话
func GetUploadSessionByUserAndFileMD5(db *gorm.DB, userID uint, fileMD5 string) (*UploadSession, error) {
	var session UploadSession
	err := db.Where("user_id = ? AND file_md5 = ?", userID, fileMD5).First(&session).Error
	return &session, err
}

// UpdateUploadSession 更新上传会话
func UpdateUploadSession(db *gorm.DB, session *UploadSession) error {
	return db.Save(session).Error
}

// DeleteUploadSession 删除上传会话
func DeleteUploadSession(db *gorm.DB, id uint) error {
	return db.Delete(&UploadSession{}, id).Error
}

// GetActiveUploadSessionsByUser 获取用户的所有活跃上传会话
func GetActiveUploadSessionsByUser(db *gorm.DB, userID uint) ([]UploadSession, error) {
	var sessions []UploadSession
	err := db.Where("user_id = ? AND status = 'uploading' AND expired_at > ?", userID, time.Now()).Find(&sessions).Error
	return sessions, err
}

// GetExpiredUploadSessions 获取所有过期的上传会话
func GetExpiredUploadSessions(db *gorm.DB) ([]UploadSession, error) {
	var sessions []UploadSession
	err := db.Where("expired_at < ? AND status = 'uploading'", time.Now()).Find(&sessions).Error
	return sessions, err
}
