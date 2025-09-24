package controllers

import (
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"
)

type FileController struct {
	fileService    *services.FileService
	folderService  *services.FolderService
	storageService *services.StorageService
}

func NewFileController(fileService *services.FileService, folderService *services.FolderService, storageService *services.StorageService) *FileController {
	return &FileController{
		fileService:    fileService,
		folderService:  folderService,
		storageService: storageService,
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
func (c *FileController) UploadFiles(ctx *gin.Context) {
	utils.Debug("Handling file upload request")

	// 获取上传的文件
	form, err := ctx.MultipartForm()
	if err != nil {
		utils.Error("Failed to parse form data: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Failed to parse form data"})
		return
	}
	files := form.File["files"]

	// 获取文件夹ID（可选）
	folderID, _ := strconv.ParseUint(ctx.PostForm("folder_id"), 10, 32)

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

	// 如果指定了文件夹ID，则验证文件夹是否属于当前用户
	if folderID > 0 {
		folder, err := c.folderService.GetFolderByID(uint(folderID))
		if err != nil {
			utils.Error("Failed to get folder with ID %d: %v", uint(folderID), err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get folder"})
			return
		}
		if folder.UserID != userID {
			utils.Error("User %d does not have permission to access folder %d", userID, folderID)
			ctx.JSON(http.StatusForbidden, gin.H{"error": "Forbidden"})
			return
		}
	} else {
		utils.Info("No folder ID specified")
		ctx.JSON(http.StatusOK, gin.H{"message": "No folder ID specified"})
		return
	}

	var uploaded []*models.File
	// 上传文件
	for _, file := range files {
		src, err := file.Open()
		utils.Info("Uploading file '%s' (size: %d) to folder %d for user %d", file.Filename, file.Size, folderID, userID)
		if err != nil {
			utils.Error("Failed to open uploaded file: %v", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to open uploaded file"})
			return
		}
		defer src.Close()

		fileModel, err := c.fileService.UploadFile(src, file.Filename, file.Size, uint(folderID), userID)
		if err != nil {
			utils.Error("Failed to upload file '%s': %v", file.Filename, err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		utils.Info("File uploaded successfully, ID: %d, Name: %s", fileModel.ID, fileModel.Name)
		uploaded = append(uploaded, fileModel)
	}

	ctx.JSON(http.StatusCreated, uploaded)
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

	utils.Info("Downloading file with ID %d for user %d", uint(fileID), userID)

	// 通过服务层获取文件流
	fileStream, fileName, err := c.fileService.DownloadFile(uint(fileID), userID)
	if err != nil {
		utils.Error("Failed to download file with ID %d for user %d: %v", uint(fileID), userID, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
		return
	}
	defer fileStream.Close()

	// 提供文件下载
	utils.Info("Providing file download for '%s'", fileName)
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

func (c *FileController) DeleteFile(ctx *gin.Context) {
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

	// 获取文件ID参数
	fileIDStr := ctx.Param("id")
	fileID, err := strconv.ParseUint(fileIDStr, 10, 32)
	if err != nil {
		utils.Warn("Invalid file ID provided: %s", fileIDStr)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid file ID"})
		return
	}

	// 调用服务层删除文件
	err = c.fileService.DeleteFile(uint(fileID), userID)
	if err != nil {
		utils.Error("Failed to delete file with ID %d for user %d: %v", uint(fileID), userID, err)
		ctx.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
		return
	}

	utils.Info("File deleted successfully, ID: %d, User ID: %d", uint(fileID), userID)
	ctx.JSON(http.StatusOK, gin.H{"message": "File deleted successfully"})
}
