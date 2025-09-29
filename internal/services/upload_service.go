package services

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gorm.io/gorm"

	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/utils"
)

// UploadService 断点续传服务
type UploadService struct {
	Db        *gorm.DB
	ChunkSize int64 // 分片大小配置
}

// NewUploadService 创建断点续传服务实例
func NewUploadService(db *gorm.DB, chunkSize int64) *UploadService {
	// 如果未设置分片大小，则使用默认值1MB
	if chunkSize <= 0 {
		chunkSize = 1024 * 1024 // 1MB
	}

	return &UploadService{
		Db:        db,
		ChunkSize: chunkSize,
	}
}

// InitiateUploadSession 初始化上传会话
// 参数:
//   - userID: 用户ID
//   - fileName: 文件名
//   - fileSize: 文件大小
//   - fileMD5: 文件MD5值
//   - chunkSize: 分片大小(如果为0则使用服务配置的默认值)
//
// 返回:
//   - session: 上传会话对象
//   - existed: 是否已存在相同文件可秒传
//   - err: 错误信息
func (s *UploadService) InitiateUploadSession(
	userID uint,
	fileName string,
	fileSize int64,
	fileMD5 string,
	chunkSize int64,
) (session *models.UploadSession, existed bool, err error) {
	// 如果传入的分片大小为0，则使用服务配置的默认值
	if chunkSize <= 0 {
		chunkSize = s.ChunkSize
	}

	// 计算分片数量
	chunkCount := int((fileSize + chunkSize - 1) / chunkSize)

	// 检查用户是否有足够的存储空间
	hasEnough, err := models.HasEnoughStorage(s.Db, userID, fileSize)
	if err != nil {
		return nil, false, fmt.Errorf("failed to check storage space: %w", err)
	}
	if !hasEnough {
		return nil, false, fmt.Errorf("insufficient storage space")
	}

	// 检查是否已存在相同的文件可以秒传
	existingFile, err := models.GetFileByMD5AndUser(s.Db, fileMD5, userID)
	if err == nil && existingFile != nil {
		// 存在相同文件，可以秒传
		session = &models.UploadSession{
			UserID:         userID,
			FileName:       fileName,
			FileSize:       fileSize,
			FileMD5:        fileMD5,
			ChunkSize:      chunkSize,
			ChunkCount:     chunkCount,
			UploadedChunks: chunkCount, // 秒传情况下所有分片都已上传
			Status:         "completed",
			ExpiredAt:      time.Now().Add(24 * time.Hour),
		}
		return session, true, nil
	}

	// 创建新的上传会话
	session = &models.UploadSession{
		UserID:         userID,
		FileName:       fileName,
		FileSize:       fileSize,
		FileMD5:        fileMD5,
		ChunkSize:      chunkSize,
		ChunkCount:     chunkCount,
		UploadedChunks: 0,
		Status:         "uploading",
		ExpiredAt:      time.Now().Add(24 * time.Hour), // 24小时后过期
	}

	err = models.CreateUploadSession(s.Db, session)
	if err != nil {
		return nil, false, fmt.Errorf("failed to create upload session: %w", err)
	}

	return session, false, nil
}

// GetMissingChunks 获取缺失的分片列表
func (s *UploadService) GetMissingChunks(sessionID uint) ([]int, error) {
	session, err := models.GetUploadSessionByID(s.Db, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get upload session: %w", err)
	}

	// 如果会话已完成，没有缺失的分片
	if session.Status == "completed" {
		return []int{}, nil
	}

	// 获取所有已上传的分片
	uploadedChunkList, err := models.GetUploadedChunks(s.Db, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get uploaded chunks: %w", err)
	}

	// 将已上传的分片列表转换为map，便于快速查找
	uploadedChunks := make(map[int]bool)
	for _, chunk := range uploadedChunkList {
		uploadedChunks[chunk.ChunkIndex] = true
	}

	// 计算缺失的分片
	missingChunks := []int{}
	uploadedCount := 0
	
	// 分片索引从0开始（数据库中也是0基索引）
	for i := 0; i < session.ChunkCount; i++ {
		if _, exists := uploadedChunks[i]; exists {
			uploadedCount++
		} else {
			missingChunks = append(missingChunks, i)
		}
	}

	// 更新会话中的已上传分片数量
	session.UploadedChunks = uploadedCount
	err = models.UpdateUploadSession(s.Db, session)
	if err != nil {
		utils.Warn("Failed to update session uploaded chunks count: %v", err)
	}

	return missingChunks, nil
}

// UploadChunk 上传分片
func (s *UploadService) UploadChunk(
	sessionID uint,
	chunkIndex int,
	chunkPath string,
	chunkSize int64,
	chunkMD5 string,
) error {
	// 获取上传会话
	session, err := models.GetUploadSessionByID(s.Db, sessionID)
	if err != nil {
		return fmt.Errorf("failed to get upload session: %w", err)
	}

	// 检查会话状态
	if session.Status != "uploading" {
		return fmt.Errorf("upload session is not in uploading status")
	}

	// 检查分片索引是否有效
	if chunkIndex < 0 || chunkIndex >= session.ChunkCount {
		return fmt.Errorf("invalid chunk index: %d", chunkIndex)
	}

	// 检查分片是否已存在
	chunk, err := models.GetUploadChunk(s.Db, sessionID, chunkIndex)
	if err != nil && err != gorm.ErrRecordNotFound {
		return fmt.Errorf("failed to query chunk: %w", err)
	}

	// 如果分片记录不存在，则创建新记录
	if err == gorm.ErrRecordNotFound {
		chunk = &models.UploadChunk{
			SessionID:  sessionID,
			ChunkIndex: chunkIndex,
			ChunkPath:  chunkPath,
			ChunkSize:  chunkSize,
			MD5:        chunkMD5,
			Uploaded:   true, // 标记为已上传
		}
		err = models.CreateUploadChunk(s.Db, chunk)
		if err != nil {
			return fmt.Errorf("failed to create chunk record: %w", err)
		}
	} else {
		// 如果分片记录已存在，更新记录
		chunk.ChunkPath = chunkPath
		chunk.ChunkSize = chunkSize
		chunk.MD5 = chunkMD5
		chunk.Uploaded = true
		err = models.UpdateUploadChunk(s.Db, chunk)
		if err != nil {
			return fmt.Errorf("failed to update chunk record: %w", err)
		}
	}

	// 更新上传会话的已上传分片数
	session.UploadedChunks++
	err = s.Db.Model(&models.UploadSession{}).Where("id = ?", sessionID).Update("uploaded_chunks", session.UploadedChunks).Error
	if err != nil {
		return fmt.Errorf("failed to update session uploaded chunks count: %w", err)
	}

	utils.Info("Chunk %d uploaded successfully for session %d", chunkIndex, sessionID)
	return nil
}

// CompleteUpload 完成上传，合并分片并创建文件记录
func (s *UploadService) CompleteUpload(sessionID uint, folderID, userID uint, uploadBasePath string) (*models.File, error) {
	// 获取上传会话
	session, err := models.GetUploadSessionByID(s.Db, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get upload session: %w", err)
	}

	// 检查会话状态
	if session.Status != "uploading" {
		return nil, fmt.Errorf("upload session is not in uploading status")
	}

	// 检查是否所有分片都已上传
	if session.UploadedChunks != session.ChunkCount {
		return nil, fmt.Errorf("not all chunks are uploaded, uploaded: %d, total: %d", session.UploadedChunks, session.ChunkCount)
	}

	// 获取所有分片
	var chunks []models.UploadChunk
	err = s.Db.Where("session_id = ?", sessionID).Order("chunk_index").Find(&chunks).Error
	if err != nil {
		return nil, fmt.Errorf("failed to query chunks: %w", err)
	}

	// 确保目标文件路径存在
	userUploadPath := filepath.Join(uploadBasePath, fmt.Sprintf("user_%d", userID))
	err = os.MkdirAll(userUploadPath, os.ModePerm)
	if err != nil {
		return nil, fmt.Errorf("failed to create user upload directory: %w", err)
	}

	// 生成目标文件路径
	filePath := filepath.Join(userUploadPath, session.FileName)

	// 创建目标文件
	dstFile, err := os.Create(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create destination file: %w", err)
	}
	defer dstFile.Close()

	// 合并所有分片
	for _, chunk := range chunks {
		// 打开分片文件
		chunkFile, err := os.Open(chunk.ChunkPath)
		if err != nil {
			return nil, fmt.Errorf("failed to open chunk file %s: %w", chunk.ChunkPath, err)
		}

		// 复制分片内容到目标文件
		_, err = dstFile.ReadFrom(chunkFile)
		chunkFile.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to copy chunk %d to destination file: %w", chunk.ChunkIndex, err)
		}

		// 删除分片文件
		os.Remove(chunk.ChunkPath)
	}

	// 创建文件记录
	fileModel := &models.File{
		Name:     session.FileName,
		Path:     filePath,
		FolderID: folderID,
		UserID:   userID,
		Size:     session.FileSize,
		MD5:      session.FileMD5,
	}

	// 在事务中完成操作
	err = s.Db.Transaction(func(tx *gorm.DB) error {
		// 更新会话状态为完成
		err = tx.Model(&models.UploadSession{}).Where("id = ?", sessionID).Update("status", "completed").Error
		if err != nil {
			return fmt.Errorf("failed to update session status: %w", err)
		}

		// 创建文件记录
		if err := models.CreateFile(tx, fileModel); err != nil {
			return fmt.Errorf("failed to create file record: %w", err)
		}

		// 更新用户存储使用量
		if err := models.UpdateStorageUsed(tx, userID, session.FileSize); err != nil {
			return fmt.Errorf("failed to update user storage usage: %w", err)
		}

		return nil
	})

	if err != nil {
		os.Remove(filePath) // 清理已创建的文件
		return nil, err
	}

	utils.Info("Upload completed successfully, file ID: %d, name: %s", fileModel.ID, fileModel.Name)
	return fileModel, nil
}

// CancelUpload 取消上传会话并清理相关资源
func (s *UploadService) CancelUpload(sessionID uint) error {
	// 获取所有分片
	var chunks []models.UploadChunk
	err := s.Db.Where("session_id = ?", sessionID).Find(&chunks).Error
	if err != nil {
		return fmt.Errorf("failed to query chunks: %w", err)
	}

	// 删除所有分片文件
	for _, chunk := range chunks {
		if chunk.ChunkPath != "" {
			os.Remove(chunk.ChunkPath)
		}
	}

	// 更新会话状态为取消
	err = s.Db.Model(&models.UploadSession{}).Where("id = ?", sessionID).Update("status", "cancelled").Error
	if err != nil {
		return fmt.Errorf("failed to update session status: %w", err)
	}

	utils.Info("Upload session %d cancelled", sessionID)
	return nil
}
