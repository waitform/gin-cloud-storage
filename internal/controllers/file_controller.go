package controllers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"
)

type FileController struct {
	fileService   *services.FileService
	folderService *services.FolderService
}

func NewFileController(fileService *services.FileService, folderService *services.FolderService) *FileController {
	return &FileController{
		fileService:   fileService,
		folderService: folderService,
	}
}

// UploadFile 上传文件
// @Summary 上传文件
// @Description 上传文件到指定文件夹
// @Tags files
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "文件"
// @Param folder_id formData int false "文件夹ID"
// @Success 201 {object} models.File
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /files/upload [post]
func (c *FileController) UploadFile(ctx *gin.Context) {
	utils.Debug("Handling file upload request")
	
	// 获取上传的文件
	file, err := ctx.FormFile("file")
	if err != nil {
		utils.Warn("File is required in upload request")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "File is required"})
		return
	}

	// 获取文件夹ID（可选）
	folderIDStr := ctx.PostForm("folder_id")
	var folderID uint
	if folderIDStr != "" {
		id, err := strconv.ParseUint(folderIDStr, 10, 32)
		if err != nil {
			utils.Warn("Invalid folder ID provided: %s", folderIDStr)
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid folder ID"})
			return
		}
		folderID = uint(id)
		
		// 验证文件夹是否存在
		_, err = c.folderService.GetFolderByID(folderID)
		if err != nil {
			utils.Warn("Folder not found with ID: %d", folderID)
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "Folder not found"})
			return
		}
	}

	// 暂时使用测试用户ID，实际应该从JWT token中获取
	userID := uint(1)
	utils.Info("Uploading file '%s' (size: %d) to folder %d for user %d", file.Filename, file.Size, folderID, userID)

	// 上传文件
	fileModel, err := c.fileService.UploadFile(file, folderID, userID)
	if err != nil {
		utils.Error("Failed to upload file '%s': %v", file.Filename, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("File uploaded successfully, ID: %d, Name: %s", fileModel.ID, fileModel.Name)
	ctx.JSON(http.StatusCreated, fileModel)
}

// DownloadFile 下载文件
// @Summary 下载文件
// @Description 下载指定ID的文件
// @Tags files
// @Accept json
// @Produce application/octet-stream
// @Param id path int true "文件ID"
// @Success 200 {object} file
// @Failure 400 {object} map[string]interface{}
// @Failure 404 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /files/{id}/download [get]
func (c *FileController) DownloadFile(ctx *gin.Context) {
	utils.Debug("Handling file download request")
	
	fileID, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil {
		utils.Warn("Invalid file ID provided: %s", ctx.Param("id"))
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid file ID"})
		return
	}

	// 暂时使用测试用户ID，实际应该从JWT token中获取
	userID := uint(1)
	utils.Info("Downloading file with ID %d for user %d", uint(fileID), userID)

	// 获取文件信息
	file, err := c.fileService.GetFileByID(uint(fileID), userID)
	if err != nil {
		utils.Error("File not found with ID %d for user %d: %v", uint(fileID), userID, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
		return
	}

	// 提供文件下载
	utils.Info("Providing file download for '%s'", file.Name)
	ctx.Header("Content-Description", "File Transfer")
	ctx.Header("Content-Transfer-Encoding", "binary")
	ctx.Header("Content-Disposition", "attachment; filename="+file.Name)
	ctx.Header("Content-Type", "application/octet-stream")
	ctx.File(file.Path)
}