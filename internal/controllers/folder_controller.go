package controllers

import (
	"net/http"
	"strconv"

	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"

	"github.com/gin-gonic/gin"
)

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

	// 暂时使用测试用户ID，实际应该从JWT token中获取
	userID := uint(1)
	utils.Info("Getting root folders for user %d", userID)

	folders, err := c.folderService.GetRootFolders(userID)
	if err != nil {
		utils.Error("Failed to get root folders for user %d: %v", userID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("Returning %d root folders for user %d", len(folders), userID)
	ctx.JSON(http.StatusOK, folders)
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

	utils.Info("Getting folder with ID %d", uint(folderID))

	folder, err := c.folderService.GetFolderByID(uint(folderID))
	if err != nil {
		utils.Error("Failed to get folder with ID %d: %v", uint(folderID), err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("Returning folder details, ID: %d, Name: %s", folder.ID, folder.Name)
	ctx.JSON(http.StatusOK, folder)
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

	// 暂时使用测试用户ID，实际应该从JWT token中获取
	userID := uint(1)
	utils.Info("Creating folder '%s' under parent %d for user %d", req.Name, req.ParentID, userID)

	folder, err := c.folderService.CreateFolder(req.Name, &req.ParentID, userID)
	if err != nil {
		utils.Error("Failed to create folder '%s' under parent %d for user %d: %v", req.Name, req.ParentID, userID, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("Folder created successfully, ID: %d, Name: %s", folder.ID, folder.Name)
	ctx.JSON(http.StatusCreated, folder)
}
