package models

import (
	"gorm.io/gorm"
)

// UploadChunk 上传分片模型
type UploadChunk struct {
	gorm.Model
	SessionID  uint   `gorm:"not null;index" json:"session_id"`    // 关联的会话ID
	ChunkIndex int    `gorm:"not null;index" json:"chunk_index"`   // 分片索引
	ChunkPath  string `gorm:"not null" json:"chunk_path"`          // 分片存储路径
	ChunkSize  int64  `gorm:"not null" json:"chunk_size"`          // 分片大小
	MD5        string `gorm:"size:32" json:"md5"`                  // 分片MD5值
	Uploaded   bool   `gorm:"default:false;index" json:"uploaded"` // 是否已上传完成
}

// CreateUploadChunk 创建上传分片记录
func CreateUploadChunk(db *gorm.DB, chunk *UploadChunk) error {
	return db.Create(chunk).Error
}

// GetUploadChunk 获取指定会话的指定分片
func GetUploadChunk(db *gorm.DB, sessionID uint, chunkIndex int) (*UploadChunk, error) {
	var chunk UploadChunk
	err := db.Where("session_id = ? AND chunk_index = ?", sessionID, chunkIndex).First(&chunk).Error
	return &chunk, err
}

// UpdateUploadChunk 更新上传分片记录
func UpdateUploadChunk(db *gorm.DB, chunk *UploadChunk) error {
	return db.Save(chunk).Error
}

// GetUploadedChunks 获取会话已上传的分片列表
func GetUploadedChunks(db *gorm.DB, sessionID uint) ([]UploadChunk, error) {
	var chunks []UploadChunk
	err := db.Where("session_id = ? AND uploaded = ?", sessionID, true).Order("chunk_index").Find(&chunks).Error
	return chunks, err
}

// GetAllChunksBySessionID 获取会话的所有分片
func GetAllChunksBySessionID(db *gorm.DB, sessionID uint) ([]UploadChunk, error) {
	var chunks []UploadChunk
	err := db.Where("session_id = ?", sessionID).Order("chunk_index").Find(&chunks).Error
	return chunks, err
}

// MarkChunkAsUploaded 标记分片为已上传
func MarkChunkAsUploaded(db *gorm.DB, sessionID uint, chunkIndex int) error {
	return db.Model(&UploadChunk{}).Where("session_id = ? AND chunk_index = ?", sessionID, chunkIndex).
		Update("uploaded", true).Error
}

// DeleteUploadChunks 删除会话的所有分片记录
func DeleteUploadChunks(db *gorm.DB, sessionID uint) error {
	return db.Where("session_id = ?", sessionID).Delete(&UploadChunk{}).Error
}

// DeleteUploadChunk 删除指定的分片记录
func DeleteUploadChunk(db *gorm.DB, sessionID uint, chunkIndex int) error {
	return db.Where("session_id = ? AND chunk_index = ?", sessionID, chunkIndex).Delete(&UploadChunk{}).Error
}

// GetUnuploadedChunks 获取会话未上传的分片列表
func GetUnuploadedChunks(db *gorm.DB, sessionID uint) ([]UploadChunk, error) {
	var chunks []UploadChunk
	err := db.Where("session_id = ? AND uploaded = ?", sessionID, false).Order("chunk_index").Find(&chunks).Error
	return chunks, err
}
