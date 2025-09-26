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
	"gorm.io/gorm"
)

// ShareDTO 用于API响应的分享数据传输对象，避免循环依赖
type ShareDTO struct {
	ID         uint       `json:"id"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	FileID     uint       `json:"file_id"`
	File       FileDTO    `json:"file"`
	UserID     uint       `json:"user_id"`
	Token      string     `json:"token"`
	MaxVisits  *uint      `json:"max_visits"`
	VisitCount uint       `json:"visit_count"`
	ExpireAt   *time.Time `json:"expire_at"`
	IsActive   bool       `json:"is_active"`
}

// FileDTO 简化的文件数据传输对象
type FileDTO struct {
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
		dto.File = FileDTO{
			ID:   share.File.ID,
			Name: share.File.Name,
			Size: share.File.Size,
		}
	}

	return dto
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
	var req CreateShareRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Warn("Invalid request parameters: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	//构造服务层参数
	params := services.CreateShareParams{
		FileID:    req.FileID,
		UserID:    userID,
		Password:  req.Password,
		ExpireAt:  req.ExpireAt,
		MaxVisits: req.MaxVisits,
	}

	//调用服务层创建分享
	share, err := c.ShareService.CreateShare(params)
	if err != nil {
		utils.Error("Failed to create share: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	// 转换为DTO以避免循环依赖

	shareDTO := ToDTO(share)
	utils.Info("Share created successfully with token: %s", share.Token)
	ctx.JSON(http.StatusCreated, shareDTO)

}

// GetShareByID 根据ID获取分享信息
func (c *ShareController) GetShareByID(ctx *gin.Context) {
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

	// 获取分享ID参数
	shareIDStr := ctx.Param("id")
	shareID, err := strconv.ParseUint(shareIDStr, 10, 32)
	if err != nil {
		utils.Warn("Invalid share ID provided: %s", shareIDStr)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "无效的分享ID"})
		return
	}

	utils.Debug("Getting share by ID: %d for user: %d", uint(shareID), userID)

	// 调用服务层获取分享
	share, err := c.ShareService.GetShareByID(uint(shareID))
	if err != nil {
		utils.Error("Failed to get share by ID %d: %v", uint(shareID), err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享不存在"})
		return
	}

	// 验证分享是否属于该用户
	if share.UserID != userID {
		utils.Warn("Access denied: share %d does not belong to user %d", uint(shareID), userID)
		ctx.JSON(http.StatusForbidden, gin.H{"error": "访问被拒绝"})
		return
	}

	utils.Info("Share retrieved successfully with ID: %d", uint(shareID))
	// 转换为DTO以避免循环依赖
	shareDTO := ToDTO(share)
	ctx.JSON(http.StatusOK, shareDTO)
}

// GetMyShares 获取当前用户的所有分享
func (c *ShareController) GetMyShares(ctx *gin.Context) {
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

	utils.Debug("Getting shares for user: %d", userID)

	// 调用服务层获取用户的所有分享
	shares, err := c.ShareService.GetSharesByUserID(userID)
	if err != nil {
		utils.Error("Failed to get shares for user %d: %v", userID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "获取分享列表失败"})
		return
	}

	// 转换为DTO列表以避免循环依赖
	var shareDTOs []*ShareDTO
	for _, share := range shares {
		shareDTOs = append(shareDTOs, ToDTO(&share))
	}

	utils.Info("Retrieved %d shares for user: %d", len(shareDTOs), userID)
	ctx.JSON(http.StatusOK, shareDTOs)
}

// GetShareByToken 根据Token获取分享信息（公开接口，需要密码）
func (c *ShareController) GetShareByToken(ctx *gin.Context) {
	token := ctx.Param("token")
	if token == "" {
		utils.Warn("Token parameter is required")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Token参数不能为空"})
		return
	}

	utils.Debug("Getting share by token: %s with password", token)

	shareValue, exists := ctx.Get("share")
	if !exists {
		utils.Error("Share not found in context")
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享未验证或已过期"})
		return
	}
	share, ok := shareValue.(*models.Share)
	if !ok {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "分享信息解析失败"})
		return
	}

	// 转换为DTO以避免循环依赖
	shareDTO := ToDTO(share)

	utils.Info("Share retrieved successfully with token: %s", token)
	ctx.JSON(http.StatusOK, shareDTO)
}

// ValidateSharePassword 验证分享密码
func (c *ShareController) ValidateSharePassword(ctx *gin.Context) {
	// 获取分享Token
	token := ctx.Param("token")
	if token == "" {
		utils.Warn("Token parameter is required")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Token参数不能为空"})
		return
	}
	// 获取密码参数
	type PasswordRequest struct {
		Password string `json:"password" binding:"required"`
	}

	var req PasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Warn("Invalid request parameters: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	utils.Debug("Validating password for share with token: %s", token)

	// 获取分享信息
	share, err := c.ShareService.GetShareByToken(token)
	if err != nil {
		utils.Error("Failed to get share by token %s: %v", token, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "分享不存在或已失效"})
		return
	}

	// 验证密码
	isValid := c.ShareService.ValidateSharePassword(share, req.Password)
	if !isValid {
		utils.Warn("Password validation failed for share with token: %s", token)
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "密码错误"})
		return
	}

	// 生成分享JWT临时访问令牌，包含分享ID和token
	// 设置临时令牌有效期为1小时
	tempToken, err := utils.GenerateShareToken(share.ID, token, time.Hour)
	if err != nil {
		utils.Error("Failed to generate share token: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}

	utils.Info("Password validation successful for share with token: %s", token)
	ctx.JSON(http.StatusOK, gin.H{
		"message":     "密码验证成功",
		"share_token": tempToken,
	})
}

// DownloadSharedFile 下载分享的文件
func (c *ShareController) DownloadSharedFile(ctx *gin.Context) {
	// 获取分享Token
	token := ctx.Param("token")
	if token == "" {
		utils.Warn("Token parameter is required")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Token参数不能为空"})
		return
	}

	utils.Debug("Downloading shared file with token: %s", token)

	// 获取分享信息（从上下文中获取）
	shareValue, exists := ctx.Get("share")
	if !exists {
		utils.Error("Share not found in context")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}

	share, ok := shareValue.(*models.Share)
	if !ok || share.Token != token {
		utils.Error("Token参数错误")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}

	// 增加访问次数
	if err := c.ShareService.IncrementShareVisitCount(share); err != nil {
		utils.Warn("Failed to increment visit count for share %s: %v", token, err)
		// 这里不返回错误，因为下载操作本身可能成功
	}

	// 通过文件服务下载文件
	fileStream, fileName, err := c.FileService.DownloadFile(share.FileID, share.UserID)
	if err != nil {
		utils.Error("Failed to download file %d: %v", share.FileID, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "文件不存在"})
		return
	}
	defer fileStream.Close()

	// 提供文件下载
	utils.Info("Providing shared file download for '%s'", fileName)
	ctx.Header("Content-Description", "File Transfer")
	ctx.Header("Content-Transfer-Encoding", "binary")
	ctx.Header("Content-Disposition", "attachment; filename="+fileName)
	ctx.Header("Content-Type", "application/octet-stream")

	// 将文件流写入响应
	_, err = io.Copy(ctx.Writer, fileStream)
	if err != nil {
		utils.Error("Failed to write file to response: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "文件传输失败"})
		return
	}
}

// CancelShare 取消分享
func (c *ShareController) CancelShare(ctx *gin.Context) {
	utils.Debug("Handling cancel share request")

	shareID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		utils.Warn("Invalid share ID provided: %s", ctx.Param("id"))
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "分享ID格式不正确"})
		return
	}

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

	utils.Info("Cancelling share with ID %d for user %d", uint(shareID), userID)

	if err := c.ShareService.CancelShare(uint(shareID), userID); err != nil {
		utils.Error("Failed to cancel share with ID %d for user %d: %v", uint(shareID), userID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "取消分享失败"})
		return
	}

	utils.Info("Share cancelled successfully with ID: %d", uint(shareID))
	ctx.JSON(http.StatusOK, gin.H{"message": "分享已取消"})
}

// DeleteShare 删除分享
func (c *ShareController) DeleteShare(ctx *gin.Context) {
	utils.Debug("Handling delete share request")

	shareID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		utils.Warn("Invalid share ID provided: %s", ctx.Param("id"))
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "分享ID格式不正确"})
		return
	}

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

	utils.Info("Deleting share with ID %d for user %d", uint(shareID), userID)

	if err := c.ShareService.DeleteShare(uint(shareID), userID); err != nil {
		utils.Error("Failed to delete share with ID %d for user %d: %v", uint(shareID), userID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "删除分享失败"})
		return
	}

	utils.Info("Share deleted successfully with ID: %d", uint(shareID))
	ctx.JSON(http.StatusOK, gin.H{"message": "分享删除成功"})
}

// ValidateShareTokenMiddleware 验证分享令牌的中间件
func (c *ShareController) ValidateShareTokenMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// 获取分享Token
		token := ctx.Param("token")
		if token == "" {
			utils.Warn("Token parameter is required")
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "Token参数不能为空"})
			ctx.Abort()
			return
		}

		// 获取临时访问令牌（从请求头或查询参数中）
		shareToken := ctx.Query("share_token")
		if shareToken == "" {
			shareToken = ctx.GetHeader("Share-Token")
		}

		if shareToken == "" {
			utils.Warn("Share token is required for token: %s", token)
			// 重定向到验证界面
			ctx.Redirect(http.StatusFound, "/shares/"+token+"/verify")
			ctx.Abort()
			return
		}

		// 解析并验证分享JWT临时令牌
		claims, err := utils.ParseShareToken(shareToken)
		if err != nil {
			utils.Warn("Invalid or expired share token: %s, error: %v", shareToken, err)
			// 重定向到验证界面
			ctx.Redirect(http.StatusFound, "/shares/"+token+"/verify")
			ctx.Abort()
			return
		}

		// 验证令牌中的token与请求的token是否匹配
		if claims.Token != token {
			utils.Warn("Share token mismatch: %s", shareToken)
			// 重定向到验证界面
			ctx.Redirect(http.StatusFound, "/shares/"+token+"/verify")
			ctx.Abort()
			return
		}

		// 获取分享信息
		share, err := c.ShareService.GetShareByToken(token)
		if err != nil {
			utils.Error("Failed to get share by token %s: %v", token, err)
			ctx.JSON(http.StatusNotFound, gin.H{"error": "分享不存在或已失效"})
			ctx.Abort()
			return
		}

		// 验证令牌中的分享ID与请求的分享ID是否匹配
		if claims.ShareID != share.ID {
			utils.Warn("Share ID mismatch in share token: %s", shareToken)
			// 重定向到验证界面
			ctx.Redirect(http.StatusFound, "/shares/"+token+"/verify")
			ctx.Abort()
			return
		}

		// 继续处理请求
		ctx.Next()
	}
}
