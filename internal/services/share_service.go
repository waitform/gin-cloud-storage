package services

import (
	"fmt"
	"time"

	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/utils"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// ShareService 分享服务，负责文件分享相关的业务逻辑
type ShareService struct {
	db *gorm.DB
}

// NewShareService 创建分享服务实例
func NewShareService(db *gorm.DB) *ShareService {
	return &ShareService{db: db}
}

// CreateShareParams 创建分享的参数
type CreateShareParams struct {
	FileID    uint       // 要分享的文件ID
	UserID    uint       // 创建分享的用户ID
	Password  string     // 分享密码（可选）
	ExpireAt  *time.Time // 过期时间（可选）
	MaxVisits *uint      // 最大访问次数（可选）
}

// CreateShare 创建文件分享
// 生成唯一的分享Token，处理密码哈希，并保存分享记录到数据库
func (s *ShareService) CreateShare(params CreateShareParams) (*models.Share, error) {
	utils.Debug("Creating share for file %d, user %d", params.FileID, params.UserID)

	// 1. 验证文件是否存在且属于该用户
	file, err := models.GetFileByIDAndUser(s.db, params.FileID, params.UserID)
	if err != nil {
		utils.Error("File not found or access denied for file %d, user %d: %v", params.FileID, params.UserID, err)
		return nil, fmt.Errorf("file not found or access denied: %w", err)
	}

	// 2. 生成唯一token
	token := uuid.New().String()

	// 3. 处理密码哈希
	var hashedPassword string
	if params.Password != "" {
		hashed, err := bcrypt.GenerateFromPassword([]byte(params.Password), bcrypt.DefaultCost)
		if err != nil {
			utils.Error("Failed to hash password: %v", err)
			return nil, fmt.Errorf("failed to hash password: %w", err)
		}
		hashedPassword = string(hashed)
	}

	// 4. 创建分享对象
	share := &models.Share{
		FileID:    params.FileID,
		UserID:    params.UserID,
		Password:  hashedPassword,
		Token:     token,
		ExpireAt:  params.ExpireAt,
		MaxVisits: params.MaxVisits,
	}

	// 5. 保存到数据库
	if err := models.CreateShare(s.db, share); err != nil {
		utils.Error("Failed to create share in database: %v", err)
		return nil, fmt.Errorf("failed to create share: %w", err)
	}

	// 6. 手动设置文件信息
	share.File = *file

	utils.Info("Share created successfully with token %s for file %d", token, params.FileID)
	return share, nil
}

// GetShareByToken 根据Token获取分享（用于访问分享）
// 会验证分享是否有效（未过期、未达到最大访问次数、处于激活状态）
func (s *ShareService) GetShareByToken(token string) (*models.Share, error) {
	utils.Debug("Getting share by token: %s", token)

	share, err := models.GetShareByToken(s.db, token)
	if err != nil {
		utils.Warn("Share not found with token: %s", token)
		return nil, fmt.Errorf("share not found: %w", err)
	}

	// 检查分享是否过期
	if share.IsExpired() {
		utils.Warn("Share with token %s has expired", token)
		return nil, fmt.Errorf("share has expired")
	}

	// 检查是否达到最大访问次数
	if share.HasReachedMaxVisits() {
		utils.Warn("Share with token %s has reached maximum visits", token)
		return nil, fmt.Errorf("share has reached maximum visits")
	}

	utils.Info("Share retrieved successfully with token %s", token)
	return share, nil
}

// GetShareByID 根据ID获取分享
func (s *ShareService) GetShareByID(id uint) (*models.Share, error) {
	utils.Debug("Getting share by ID: %d", id)

	share, err := models.GetShareByID(s.db, id)
	if err != nil {
		utils.Error("Failed to get share by ID %d: %v", id, err)
		return nil, fmt.Errorf("share not found: %w", err)
	}

	utils.Info("Share retrieved successfully with ID %d", id)
	return share, nil
}

// GetSharesByUserID 获取用户的所有分享
func (s *ShareService) GetSharesByUserID(userID uint) ([]models.Share, error) {
	utils.Debug("Getting shares for user: %d", userID)

	shares, err := models.GetSharesByUserID(s.db, userID)
	if err != nil {
		utils.Error("Failed to get shares for user %d: %v", userID, err)
		return nil, fmt.Errorf("failed to get shares: %w", err)
	}

	utils.Info("Retrieved %d shares for user %d", len(shares), userID)
	return shares, nil
}

// DeleteShare 删除分享（硬删除）
func (s *ShareService) DeleteShare(id uint, userID uint) error {
	utils.Debug("Deleting share with ID: %d, user: %d", id, userID)

	// 验证分享是否属于该用户
	share, err := models.GetShareByID(s.db, id)
	if err != nil {
		utils.Error("Failed to get share by ID %d: %v", id, err)
		return fmt.Errorf("share not found: %w", err)
	}

	// 检查分享是否属于该用户
	if share.UserID != userID {
		utils.Warn("User %d is not authorized to delete share %d", userID, id)
		return fmt.Errorf("unauthorized to delete this share")
	}

	// 删除分享记录
	if err := models.DeleteShare(s.db, id); err != nil {
		utils.Error("Failed to delete share %d: %v", id, err)
		return fmt.Errorf("failed to delete share: %w", err)
	}

	utils.Info("Share deleted successfully with ID: %d", id)
	return nil
}

// IncrementShareVisitCount 增加分享访问次数
func (s *ShareService) IncrementShareVisitCount(share *models.Share) error {
	utils.Debug("Incrementing visit count for share with ID: %d", share.ID)

	if err := share.IncrementVisitCount(s.db); err != nil {
		utils.Error("Failed to increment visit count for share %d: %v", share.ID, err)
		return fmt.Errorf("failed to increment visit count: %w", err)
	}

	utils.Info("Visit count incremented for share with ID: %d, new count: %d", share.ID, share.VisitCount)
	return nil
}

// ValidateSharePassword 验证分享密码
func (s *ShareService) ValidateSharePassword(share *models.Share, password string) bool {
	utils.Debug("Validating password for share with ID: %d", share.ID)

	if share.Password == "" {
		utils.Info("Share with ID %d has no password protection", share.ID)
		return true // 无密码保护
	}

	// 使用bcrypt验证密码
	err := bcrypt.CompareHashAndPassword([]byte(share.Password), []byte(password))
	isValid := err == nil

	if isValid {
		utils.Info("Password validation successful for share with ID: %d", share.ID)
	} else {
		utils.Warn("Password validation failed for share with ID: %d", share.ID)
	}

	return isValid
}

// CancelShare 取消分享（软删除）
func (s *ShareService) CancelShare(id uint, userID uint) error {
	utils.Debug("Cancelling share with ID: %d, user: %d", id, userID)

	// 验证分享是否属于该用户
	share, err := models.GetShareByID(s.db, id)
	if err != nil {
		utils.Error("Failed to get share by ID %d: %v", id, err)
		return fmt.Errorf("share not found: %w", err)
	}

	// 检查分享是否属于该用户
	if share.UserID != userID {
		utils.Warn("User %d is not authorized to cancel share %d", userID, id)
		return fmt.Errorf("unauthorized to cancel this share")
	}

	// 设置为非激活状态
	share.IsActive = false
	if err := models.UpdateShare(s.db, share); err != nil {
		utils.Error("Failed to cancel share %d: %v", id, err)
		return fmt.Errorf("failed to cancel share: %w", err)
	}

	utils.Info("Share cancelled successfully with ID: %d", id)
	return nil
}
