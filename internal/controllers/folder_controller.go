package controllers

import (
	"net/http"
	"strconv"
	"time"

	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"

	"github.com/gin-gonic/gin"
)

// FolderDTO 用于API响应的文件夹数据传输对象
type FolderDTO struct {
	ID        uint             `json:"id"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
	Name      string           `json:"name"`
	ParentID  *uint            `json:"parent_id"`
	UserID    uint             `json:"user_id"`
	DeletedAt *time.Time       `json:"deleted_at"`
	Children  []*FolderDTO     `json:"children,omitempty"`
	Files     []*FolderFileDTO `json:"files,omitempty"`
}

// FolderFileDTO 文件夹中的简化文件信息
type FolderFileDTO struct {
	ID        uint      `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
}

// ToFolderDTO 将Folder模型转换为DTO
func ToFolderDTO(folder *models.Folder) *FolderDTO {
	var deletedAt *time.Time
	if folder.DeletedAt.Valid {
		deletedAt = &folder.DeletedAt.Time
	}

	dto := &FolderDTO{
		ID:        folder.ID,
		CreatedAt: folder.CreatedAt,
		UpdatedAt: folder.UpdatedAt,
		Name:      folder.Name,
		ParentID:  folder.ParentID,
		UserID:    folder.UserID,
		DeletedAt: deletedAt,
	}

	// 转换子文件夹
	if folder.Children != nil {
		dto.Children = make([]*FolderDTO, len(folder.Children))
		for i := range folder.Children {
			dto.Children[i] = &FolderDTO{
				ID:        folder.Children[i].ID,
				CreatedAt: folder.Children[i].CreatedAt,
				UpdatedAt: folder.Children[i].UpdatedAt,
				Name:      folder.Children[i].Name,
				ParentID:  folder.Children[i].ParentID,
				UserID:    folder.Children[i].UserID,
				DeletedAt: deletedAt,
			}
		}
	}

	// 转换文件
	if folder.Files != nil {
		dto.Files = make([]*FolderFileDTO, len(folder.Files))
		for i := range folder.Files {
			dto.Files[i] = &FolderFileDTO{
				ID:        folder.Files[i].ID,
				CreatedAt: folder.Files[i].CreatedAt,
				UpdatedAt: folder.Files[i].UpdatedAt,
				Name:      folder.Files[i].Name,
				Size:      folder.Files[i].Size,
			}
		}
	}

	return dto
}

// ToFolderListDTO 将文件夹模型列表转换为DTO列表
func ToFolderListDTO(folders []*models.Folder) []*FolderDTO {
	folderDTOs := make([]*FolderDTO, len(folders))
	for i, folder := range folders {
		folderDTOs[i] = ToFolderDTO(folder)
	}
	return folderDTOs
}

type FolderController struct {
	folderService *services.FolderService
}

func NewFolderController(folderService *services.FolderService) *FolderController {
	return &FolderController{
		folderService: folderService,
	}
}

// GetRootFolders 获取根文件夹
func (c *FolderController) GetRootFolders(ctx *gin.Context) {
	utils.Debug("Handling get root folders request")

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

	utils.Info("Getting root folders for user %d", userID)

	folders, err := c.folderService.GetRootFolders(userID)
	if err != nil {
		utils.Error("Failed to get root folders for user %d: %v", userID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("Returning %d root folders for user %d", len(folders), userID)
	ctx.JSON(http.StatusOK, ToFolderListDTO(folders))
}

// GetFolder 获取文件夹详情
func (c *FolderController) GetFolder(ctx *gin.Context) {
	utils.Debug("Handling get folder request")

	folderID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		utils.Warn("Invalid folder ID provided: %s", ctx.Param("id"))
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid folder ID"})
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

	utils.Info("Getting folder with ID %d", uint(folderID))

	folder, err := c.folderService.GetFolderByID(uint(folderID))
	if err != nil {
		utils.Error("Failed to get folder with ID %d: %v", uint(folderID), err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 验证文件夹是否属于当前用户
	if folder.UserID != userID {
		utils.Warn("User %d attempted to access folder %d belonging to user %d", userID, folder.ID, folder.UserID)
		ctx.JSON(http.StatusForbidden, gin.H{"error": "无权访问此文件夹"})
		return
	}

	utils.Info("Returning folder details, ID: %d, Name: %s", folder.ID, folder.Name)
	ctx.JSON(http.StatusOK, ToFolderDTO(folder))
}

// CreateFolder 创建文件夹
func (c *FolderController) CreateFolder(ctx *gin.Context) {
	utils.Debug("Handling create folder request")

	var req struct {
		Name     string `json:"name" binding:"required"`
		ParentID uint   `json:"parent_id"`
	}

	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Warn("Invalid request data for create folder: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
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

	utils.Info("Creating folder '%s' under parent %d for user %d", req.Name, req.ParentID, userID)

	folder, err := c.folderService.CreateFolder(req.Name, &req.ParentID, userID)
	if err != nil {
		utils.Error("Failed to create folder '%s' under parent %d for user %d: %v", req.Name, req.ParentID, userID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("Folder created successfully, ID: %d, Name: %s", folder.ID, folder.Name)
	ctx.JSON(http.StatusCreated, ToFolderDTO(folder))
}
