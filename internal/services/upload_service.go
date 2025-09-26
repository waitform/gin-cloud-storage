package services

import (
	"fmt"
	"io"
	"mime/multipart"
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

	// 检查用户当前进行的上传任务数量是否超过限制（每个用户最多同时进行3个上传任务）
	activeSessions, err := models.GetActiveUploadSessionsByUser(s.Db, userID)
	if err != nil {
		return nil, false, fmt.Errorf("failed to get user active upload sessions: %w", err)
	}
	if len(activeSessions) >= 3 {
		return nil, false, fmt.Errorf("user has reached maximum concurrent upload sessions limit (3)")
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
	userID uint,
	sessionID uint,
	chunkIndex int,
	chunkFile *multipart.FileHeader,
	chunkMD5 string,
	uploadPath string,
) (string, error) {
	// 获取上传会话
	session, err := models.GetUploadSessionByID(s.Db, sessionID)
	if err != nil {
		return "", fmt.Errorf("failed to get upload session: %w", err)
	}

	// 检查会话状态
	if session.Status != "uploading" {
		return "", fmt.Errorf("upload session is not in uploading status")
	}

	// 检查分片索引是否有效
	if chunkIndex < 0 || chunkIndex >= session.ChunkCount {
		return "", fmt.Errorf("invalid chunk index: %d", chunkIndex)
	}

	// 创建用户临时目录
	userTempDir := filepath.Join(uploadPath, "temp", fmt.Sprintf("user_%d", userID))
	err = os.MkdirAll(userTempDir, os.ModePerm)
	if err != nil {
		return "", fmt.Errorf("failed to create user temp directory: %w", err)
	}

	// 生成分片文件路径
	chunkPath := filepath.Join(userTempDir, fmt.Sprintf("session_%d_chunk_%d", sessionID, chunkIndex))

	// 保存分片文件
	err = s.saveChunkFile(chunkFile, chunkPath)
	if err != nil {
		_ = os.Remove(chunkPath) // 尝试清理
		return "", fmt.Errorf("failed to save chunk file: %w", err)
	}

	// 验证文件MD5
	calculatedMD5, err := utils.FileMD5(chunkPath)
	if err != nil {
		_ = os.Remove(chunkPath) // 清理已保存的分片文件
		return "", fmt.Errorf("failed to calculate chunk MD5: %w", err)
	}

	if calculatedMD5 != chunkMD5 {
		_ = os.Remove(chunkPath) // MD5不匹配时清理已保存的分片文件
		return "", fmt.Errorf("chunk MD5 mismatch")
	}

	// 获取分片大小
	chunkSize := chunkFile.Size

	// 检查分片是否已存在
	chunk, err := models.GetUploadChunk(s.Db, sessionID, chunkIndex)
	if err != nil && err != gorm.ErrRecordNotFound {
		_ = os.Remove(chunkPath) // 清理已保存的分片文件
		return "", fmt.Errorf("failed to query chunk: %w", err)
	}

	var oldChunkPath string
	// 如果分片记录不存在，则创建新记录
	if err == gorm.ErrRecordNotFound {
		chunk = &models.UploadChunk{
			SessionID:  sessionID,
			ChunkIndex: chunkIndex,
			ChunkPath:  chunkPath,
			ChunkSize:  int64(chunkSize),
			MD5:        chunkMD5,
			Uploaded:   true, // 标记为已上传
		}
		err = models.CreateUploadChunk(s.Db, chunk)
		if err != nil {
			_ = os.Remove(chunkPath) // 清理已保存的分片文件
			return "", fmt.Errorf("failed to create chunk record: %w", err)
		}
	} else {
		// 如果分片记录已存在，更新记录
		oldChunkPath = chunk.ChunkPath // 保存旧路径以便清理
		chunk.ChunkPath = chunkPath
		chunk.ChunkSize = int64(chunkSize)
		chunk.MD5 = chunkMD5
		chunk.Uploaded = true
		err = models.UpdateUploadChunk(s.Db, chunk)
		if err != nil {
			_ = os.Remove(chunkPath) // 清理已保存的分片文件
			return "", fmt.Errorf("failed to update chunk record: %w", err)
		}
	}

	// 清理旧的分片文件
	if oldChunkPath != "" && oldChunkPath != chunkPath {
		_ = os.Remove(oldChunkPath)
	}

	// 更新上传会话的已上传分片数
	session.UploadedChunks++
	err = s.Db.Model(&models.UploadSession{}).Where("id = ?", sessionID).Update("uploaded_chunks", session.UploadedChunks).Error
	if err != nil {
		return chunkPath, fmt.Errorf("failed to update session uploaded chunks count: %w", err)
	}

	utils.Info("Chunk %d uploaded successfully for session %d", chunkIndex, sessionID)
	return chunkPath, nil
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

// CleanupExpiredSessions 清理过期的上传会话及相关临时文件
func (s *UploadService) CleanupExpiredSessions() error {
	// 获取所有过期的上传会话
	expiredSessions, err := models.GetExpiredUploadSessions(s.Db)
	if err != nil {
		return fmt.Errorf("failed to get expired upload sessions: %w", err)
	}

	// 遍历并清理每个过期会话
	for _, session := range expiredSessions {
		// 获取会话相关的所有分片
		var chunks []models.UploadChunk
		err := s.Db.Where("session_id = ?", session.ID).Find(&chunks).Error
		if err != nil {
			utils.Warn("Failed to get chunks for expired session %d: %v", session.ID, err)
			continue
		}

		// 删除所有分片文件
		for _, chunk := range chunks {
			if chunk.ChunkPath != "" {
				if err := os.Remove(chunk.ChunkPath); err != nil && !os.IsNotExist(err) {
					utils.Warn("Failed to remove chunk file %s: %v", chunk.ChunkPath, err)
				}
			}
		}

		// 删除数据库中的分片记录
		err = s.Db.Where("session_id = ?", session.ID).Delete(&models.UploadChunk{}).Error
		if err != nil {
			utils.Warn("Failed to delete chunk records for session %d: %v", session.ID, err)
			continue
		}

		// 更新会话状态为已取消
		err = s.Db.Model(&models.UploadSession{}).Where("id = ?", session.ID).Update("status", "cancelled").Error
		if err != nil {
			utils.Warn("Failed to update session %d status to cancelled: %v", session.ID, err)
			continue
		}

		utils.Info("Cleaned up expired upload session %d", session.ID)
	}

	return nil
}

func (s *UploadService) saveChunkFile(chunkFile *multipart.FileHeader, chunkPath string) error {
	// 打开上传的文件
	src, err := chunkFile.Open()
	if err != nil {
		return fmt.Errorf("failed to open uploaded file: %w", err)
	}
	defer src.Close()

	// 创建目标文件
	dst, err := os.Create(chunkPath)
	if err != nil {
		return fmt.Errorf("failed to create chunk file: %w", err)
	}
	defer dst.Close()

	// 复制文件内容
	_, err = io.Copy(dst, src)
	if err != nil {
		return fmt.Errorf("failed to save chunk file: %w", err)
	}

	return nil
}
