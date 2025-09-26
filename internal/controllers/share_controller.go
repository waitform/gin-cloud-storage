package controllers

import (
	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// ShareDTO 用于API响应的分享数据传输对象，避免循环依赖
type ShareDTO struct {
	ID         uint          `json:"id"`
	CreatedAt  time.Time     `json:"created_at"`
	UpdatedAt  time.Time     `json:"updated_at"`
	FileID     uint          `json:"file_id"`
	File       FileSimpleDTO `json:"file"`
	UserID     uint          `json:"user_id"`
	Token      string        `json:"token"`
	MaxVisits  *uint         `json:"max_visits"`
	VisitCount uint          `json:"visit_count"`
	ExpireAt   *time.Time    `json:"expire_at"`
	IsActive   bool          `json:"is_active"`
}

// FileSimpleDTO 简化的文件数据传输对象
type FileSimpleDTO struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// ToDTO 将Share模型转换为DTO
func ToDTO(share *models.Share) *ShareDTO {
	dto := &ShareDTO{
		ID:         share.ID,
		CreatedAt:  share.CreatedAt,
		UpdatedAt:  share.UpdatedAt,
		FileID:     share.FileID,
		UserID:     share.UserID,
		Token:      share.Token,
		MaxVisits:  share.MaxVisits,
		VisitCount: share.VisitCount,
		ExpireAt:   share.ExpireAt,
		IsActive:   share.IsActive,
	}

	// 只包含文件的基本信息
	if share.File.ID > 0 {
		dto.File = FileSimpleDTO{
			ID:   share.File.ID,
			Name: share.File.Name,
			Size: share.File.Size,
		}
	}

	return dto
}

// ToDTOList 将Share模型列表转换为DTO列表
func ToDTOList(shares []models.Share) []*ShareDTO {
	dtoList := make([]*ShareDTO, len(shares))
	for i, share := range shares {
		dtoList[i] = ToDTO(&share)
	}
	return dtoList
}

type ShareController struct {
	DB           *gorm.DB
	ShareService *services.ShareService
	FileService  *services.FileService
	RedisClient  *utils.RedisClient
}

func NewShareController(db *gorm.DB, shareService *services.ShareService, fileService *services.FileService, redisClient *utils.RedisClient) *ShareController {
	return &ShareController{
		DB:           db,
		ShareService: shareService,
		FileService:  fileService,
		RedisClient:  redisClient,
	}
}

// CreateShareRequest 创建分享的请求参数
type CreateShareRequest struct {
	FileID    uint       `json:"file_id" binding:"required"`
	Password  string     `json:"password"`
	ExpireAt  *time.Time `json:"expire_at"`
	MaxVisits *uint      `json:"max_visits"`
}

func (c *ShareController) CreateShare(ctx *gin.Context) {
	utils.Debug("Handling create share request")
	userIDValue, exists := ctx.Get("user_id")
	if !exists {
		utils.Error("User ID not found in context")
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "用户未认证"})
		return
	}

	userID, ok := userIDValue.(uint)
	if !ok {
		utils.Error("Failed to convert user ID to uint")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "用户ID类型错误"})
		return
	}

	// 解析请求参数
	var req CreateShareRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Warn("Invalid request data for create share: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 检查文件是否属于当前用户（仅用于验证）
	_, err := c.FileService.GetFileByID(req.FileID, userID)
	if err != nil {
		utils.Error("Failed to get file: %v", err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}

	// 创建分享参数
	params := services.CreateShareParams{
		FileID:    req.FileID,
		UserID:    userID,
		Password:  req.Password,
		ExpireAt:  req.ExpireAt,
		MaxVisits: req.MaxVisits,
	}

	// 创建分享
	share, err := c.ShareService.CreateShare(params)
	if err != nil {
		utils.Error("Failed to create share: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "创建分享失败"})
		return
	}

	utils.Info("Share created successfully, Token: %s", share.Token)
	ctx.JSON(http.StatusCreated, ToDTO(share))
}

// GetShare 获取分享详情
func (c *ShareController) GetShare(ctx *gin.Context) {
	utils.Debug("Handling get share request")

	shareID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		utils.Warn("Invalid share ID provided: %s", ctx.Param("id"))
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid share ID"})
		return
	}

	// 从JWT token中获取用户ID
	userIDValue, exists := ctx.Get("user_id")
	if !exists {
		utils.Error("User ID not found in context")
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "用户未认证"})
		return
	}

	userID, ok := userIDValue.(uint)
	if !ok {
		utils.Error("Failed to convert user ID to uint")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "用户ID类型错误"})
		return
	}

	utils.Info("Getting share with ID %d", uint(shareID))

	share, err := c.ShareService.GetShareByID(uint(shareID))
	if err != nil {
		utils.Error("Failed to get share with ID %d: %v", uint(shareID), err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 验证分享是否属于当前用户
	if share.UserID != userID {
		utils.Warn("User %d attempted to access share %d belonging to user %d", userID, share.ID, share.UserID)
		ctx.JSON(http.StatusForbidden, gin.H{"error": "无权访问此分享"})
		return
	}

	utils.Info("Returning share details, ID: %d, Token: %s", share.ID, share.Token)
	ctx.JSON(http.StatusOK, ToDTO(share))
}

// ListShares 获取用户的所有分享
func (c *ShareController) ListShares(ctx *gin.Context) {
	utils.Debug("Handling list shares request")

	// 从JWT token中获取用户ID
	userIDValue, exists := ctx.Get("user_id")
	if !exists {
		utils.Error("User ID not found in context")
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "用户未认证"})
		return
	}

	userID, ok := userIDValue.(uint)
	if !ok {
		utils.Error("Failed to convert user ID to uint")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "用户ID类型错误"})
		return
	}

	utils.Info("Getting shares for user %d", userID)

	shares, err := c.ShareService.GetSharesByUserID(userID)
	if err != nil {
		utils.Error("Failed to get shares for user %d: %v", userID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("Returning %d shares for user %d", len(shares), userID)
	ctx.JSON(http.StatusOK, ToDTOList(shares))
}

// DeleteShare 删除分享
func (c *ShareController) DeleteShare(ctx *gin.Context) {
	utils.Debug("Handling delete share request")

	shareID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		utils.Warn("Invalid share ID provided: %s", ctx.Param("id"))
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid share ID"})
		return
	}

	// 从JWT token中获取用户ID
	userIDValue, exists := ctx.Get("user_id")
	if !exists {
		utils.Error("User ID not found in context")
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "用户未认证"})
		return
	}

	userID, ok := userIDValue.(uint)
	if !ok {
		utils.Error("Failed to convert user ID to uint")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "用户ID类型错误"})
		return
	}

	utils.Info("Deleting share with ID %d", uint(shareID))

	share, err := c.ShareService.GetShareByID(uint(shareID))
	if err != nil {
		utils.Error("Failed to get share with ID %d: %v", uint(shareID), err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 验证分享是否属于当前用户
	if share.UserID != userID {
		utils.Warn("User %d attempted to delete share %d belonging to user %d", userID, share.ID, share.UserID)
		ctx.JSON(http.StatusForbidden, gin.H{"error": "无权删除此分享"})
		return
	}

	// 删除分享
	err = c.ShareService.DeleteShare(uint(shareID), userID)
	if err != nil {
		utils.Error("Failed to delete share with ID %d: %v", uint(shareID), err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("Share deleted successfully, ID: %d", uint(shareID))
	ctx.JSON(http.StatusOK, gin.H{"message": "分享删除成功"})
}

// GetShareByToken 根据Token获取分享（公开接口，不需要认证）
func (c *ShareController) GetShareByToken(ctx *gin.Context) {
	utils.Debug("Handling get share by token request")

	token := ctx.Param("token")
	if token == "" {
		utils.Warn("Token is required")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Token不能为空"})
		return
	}

	utils.Info("Getting share with token %s", token)

	share, err := c.ShareService.GetShareByToken(token)
	if err != nil {
		utils.Error("Failed to get share with token %s: %v", token, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享不存在或已失效"})
		return
	}

	// 检查分享是否有效
	if !share.IsActive {
		utils.Warn("Share %d is inactive", share.ID)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享已失效"})
		return
	}

	// 检查是否过期
	if share.ExpireAt != nil && time.Now().After(*share.ExpireAt) {
		utils.Warn("Share %d has expired", share.ID)
		// 更新分享状态为失效
		share.IsActive = false
		if err := models.UpdateShare(c.DB, share); err != nil {
			utils.Error("Failed to update share status: %v", err)
		}
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享已过期"})
		return
	}

	utils.Info("Returning share details for token %s", token)
	ctx.JSON(http.StatusOK, ToDTO(share))
}

// AccessShare 访问分享（公开接口，不需要认证）
func (c *ShareController) AccessShare(ctx *gin.Context) {
	utils.Debug("Handling access share request")

	token := ctx.Param("token")
	if token == "" {
		utils.Warn("Token is required")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Token不能为空"})
		return
	}

	// 验证密码（如果需要）
	var req struct {
		Password string `json:"password"`
	}

	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Warn("Invalid request data for access share: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 获取分享记录
	share, err := c.ShareService.GetShareByToken(token)
	if err != nil {
		utils.Error("Failed to get share with token %s: %v", token, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享不存在或已失效"})
		return
	}

	// 检查分享是否有效
	if !share.IsActive {
		utils.Warn("Share %d is inactive", share.ID)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享已失效"})
		return
	}

	// 检查是否过期
	if share.ExpireAt != nil && time.Now().After(*share.ExpireAt) {
		utils.Warn("Share %d has expired", share.ID)
		// 更新分享状态为失效
		share.IsActive = false
		if err := models.UpdateShare(c.DB, share); err != nil {
			utils.Error("Failed to update share status: %v", err)
		}
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享已过期"})
		return
	}

	// 检查访问次数限制
	if share.MaxVisits != nil && share.VisitCount >= *share.MaxVisits {
		utils.Warn("Share %d has reached max visits", share.ID)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享已达到最大访问次数"})
		return
	}

	// 验证密码
	if share.Password != "" {
		if req.Password == "" {
			utils.Warn("Password is required for share %d", share.ID)
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "需要密码"})
			return
		}

		// 使用bcrypt验证密码
		if err := bcrypt.CompareHashAndPassword([]byte(share.Password), []byte(req.Password)); err != nil {
			utils.Warn("Invalid password for share %d", share.ID)
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "密码错误"})
			return
		}
	}

	// 增加访问次数
	if err := c.ShareService.IncrementShareVisitCount(share); err != nil {
		utils.Error("Failed to increment visit count for share %d: %v", share.ID, err)
		// 这里不返回错误，只是记录日志
	}

	utils.Info("Share accessed successfully, token: %s", token)
	ctx.JSON(http.StatusOK, ToDTO(share))
}

// DownloadSharedFile 下载分享的文件（公开接口，不需要认证）
func (c *ShareController) DownloadSharedFile(ctx *gin.Context) {
	utils.Debug("Handling download shared file request")

	token := ctx.Param("token")
	if token == "" {
		utils.Warn("Token is required")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Token不能为空"})
		return
	}

	// 获取分享记录
	share, err := c.ShareService.GetShareByToken(token)
	if err != nil {
		utils.Error("Failed to get share with token %s: %v", token, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享不存在或已失效"})
		return
	}

	// 检查分享是否有效
	if !share.IsActive {
		utils.Warn("Share %d is inactive", share.ID)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享已失效"})
		return
	}

	// 检查是否过期
	if share.ExpireAt != nil && time.Now().After(*share.ExpireAt) {
		utils.Warn("Share %d has expired", share.ID)
		// 更新分享状态为失效
		share.IsActive = false
		if err := models.UpdateShare(c.DB, share); err != nil {
			utils.Error("Failed to update share status: %v", err)
		}
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享已过期"})
		return
	}

	// 检查访问次数限制
	if share.MaxVisits != nil && share.VisitCount >= *share.MaxVisits {
		utils.Warn("Share %d has reached max visits", share.ID)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享已达到最大访问次数"})
		return
	}

	// 增加访问次数
	err = c.ShareService.IncrementShareVisitCount(share)
	if err != nil {
		utils.Error("Failed to increment visit count for share %d: %v", share.ID, err)
		// 这里不返回错误，只是记录日志
	}

	// 获取文件流
	fileStream, fileName, err := c.FileService.DownloadFile(share.FileID, share.UserID)
	if err != nil {
		utils.Error("Failed to get file stream for file %d: %v", share.FileID, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}
	defer fileStream.Close()

	// 提供文件下载
	utils.Info("Providing file download for '%s'", share.File.Name)
	ctx.Header("Content-Description", "File Transfer")
	ctx.Header("Content-Transfer-Encoding", "binary")
	ctx.Header("Content-Disposition", "attachment; filename="+fileName)
	ctx.Header("Content-Type", "application/octet-stream")

	// 将文件流写入响应
	_, err = io.Copy(ctx.Writer, fileStream)
	if err != nil {
		utils.Error("Failed to write file to response: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to serve file"})
		return
	}
}

// CancelShare 取消分享
func (c *ShareController) CancelShare(ctx *gin.Context) {
	utils.Debug("Handling cancel share request")

	shareID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		utils.Warn("Invalid share ID provided: %s", ctx.Param("id"))
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid share ID"})
		return
	}

	// 从JWT token中获取用户ID
	userIDValue, exists := ctx.Get("user_id")
	if !exists {
		utils.Error("User ID not found in context")
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "用户未认证"})
		return
	}

	userID, ok := userIDValue.(uint)
	if !ok {
		utils.Error("Failed to convert user ID to uint")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "用户ID类型错误"})
		return
	}

	utils.Info("Canceling share with ID %d", uint(shareID))

	// 取消分享
	err = c.ShareService.CancelShare(uint(shareID), userID)
	if err != nil {
		utils.Error("Failed to cancel share with ID %d: %v", uint(shareID), err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("Share canceled successfully, ID: %d", uint(shareID))
	ctx.JSON(http.StatusOK, gin.H{"message": "分享取消成功"})
}
