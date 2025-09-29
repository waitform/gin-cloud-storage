package controllers

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/services"
	types "gin-cloud-storage/internal/type"

	"gin-cloud-storage/internal/utils"
)

type FileController struct {
	fileService     *services.FileService
	folderService   *services.FolderService
	storageService  *services.StorageService
	uploadService   *services.UploadService // 添加上传服务
	uploadPath      string                  // 添加上传路径配置
	transferManager *utils.FairTransferManager
}

func NewFileController(
	fileService *services.FileService,
	folderService *services.FolderService,
	storageService *services.StorageService,
	uploadService *services.UploadService,
	uploadPath string,
) *FileController {
	return &FileController{
		fileService:     fileService,
		folderService:   folderService,
		storageService:  storageService,
		uploadService:   uploadService,
		uploadPath:      uploadPath,
		transferManager: utils.Manager,
	}
}

// UploadFiles 上传文件（原有方法）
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
		// 获取MD5值
		md5 := ctx.PostForm("md5")

		// 将秒传和上传逻辑都交给服务层处理
		fileModel, err := c.fileService.UploadFileWithQuickTransfer(file, uint(folderID), userID, md5)
		if err != nil {
			utils.Error("Failed to upload file '%s': %v", file.Filename, err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		utils.Info("File processed successfully, ID: %d, Name: %s", fileModel.ID, fileModel.Name)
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

	// 创建用户限速器
	userLimiter := c.transferManager.GetUserLimiter(userID)
	defer c.transferManager.UnregisterTransfer(userID)
	var writer io.Writer
	if userLimiter != nil {
		writer = utils.NewFairRateLimitedWriter(ctx.Writer, userLimiter, utils.Manager.GetGlobalLimiter())
	}

	// 提供文件下载
	utils.Info("Providing file download for '%s'", fileName)
	ctx.Header("Content-Description", "File Transfer")
	ctx.Header("Content-Transfer-Encoding", "binary")
	ctx.Header("Content-Disposition", "attachment; filename="+fileName)
	ctx.Header("Content-Type", "application/octet-stream")

	// 将文件流写入响应
	_, err = io.Copy(writer, fileStream)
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

// PrepareUpload 初始化断点续传上传
// @Summary 初始化断点续传上传
// @Description 初始化断点续传上传，支持秒传功能
// @Tags files
// @Accept json
// @Produce json
// @Param request body types.FileUploadPrepareRequest true "上传预检请求"
// @Success 200 {object} types.FileUploadPrepareResponse
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /files/upload/prepare [post]
func (c *FileController) PrepareUpload(ctx *gin.Context) {
	utils.Debug("Handling upload prepare request")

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

	// 绑定请求参数
	var req types.FileUploadPrepareRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Error("Failed to bind request data: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 如果指定了文件夹ID，则验证文件夹是否属于当前用户
	if req.FolderID > 0 {
		folder, err := c.folderService.GetFolderByID(req.FolderID)
		if err != nil {
			utils.Error("Failed to get folder with ID %d: %v", req.FolderID, err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get folder"})
			return
		}
		if folder.UserID != userID {
			utils.Error("User %d does not have permission to access folder %d", userID, req.FolderID)
			ctx.JSON(http.StatusForbidden, gin.H{"error": "Forbidden"})
			return
		}
	}

	// 调用服务层初始化上传会话
	session, existed, err := c.uploadService.InitiateUploadSession(
		userID,
		req.FileName,
		req.FileSize,
		req.Md5,
		0, // 使用默认分片大小
	)
	if err != nil {
		utils.Error("Failed to initiate upload session: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 构造响应
	response := types.FileUploadPrepareResponse{
		SessionID:  session.ID,
		Existed:    existed,
		ChunkSize:  session.ChunkSize,
		ChunkCount: session.ChunkCount,
	}

	// 如果是秒传，直接返回文件ID
	if existed {
		// 查找已存在的文件
		existingFile, err := models.GetFileByMD5AndUser(c.fileService.Db, req.Md5, userID)
		if err != nil {
			utils.Error("Failed to get existing file: %v", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get existing file"})
			return
		}
		response.FileID = existingFile.ID
	} else {
		// 获取缺失的分片列表
		missingChunks, err := c.uploadService.GetMissingChunks(session.ID)
		if err != nil {
			utils.Error("Failed to get missing chunks: %v", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		response.MissingChunks = missingChunks
	}

	ctx.JSON(http.StatusOK, response)
}

// UploadChunk 上传分片
// @Summary 上传分片
// @Description 上传文件分片
// @Tags files
// @Accept multipart/form-data
// @Produce json
// @Param session_id formData int true "上传会话ID"
// @Param chunk_index formData int true "分片索引"
// @Param chunk_md5 formData string true "分片MD5"
// @Param chunk formData file true "分片文件"
// @Success 200 {object} types.ChunkUploadResponse
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /files/upload/chunk [post]
func (c *FileController) UploadChunk(ctx *gin.Context) {
	utils.Debug("Handling chunk upload request")

	// 从JWT token中获取用户ID
	userIDValue, exists := ctx.Get("user_id")
	if !exists {
		utils.Error("User ID not found in context")
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "用户未认证"})
		return
	}

	_, ok := userIDValue.(uint)
	if !ok {
		utils.Error("Failed to convert user ID to uint")
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "用户ID类型错误"})
		return
	}

	// 打印所有表单字段用于调试
	utils.Debug("Form fields:")
	for key, values := range ctx.Request.PostForm {
		utils.Debug("  %s: %v", key, values)
	}

	// 检查MultipartForm是否存在
	if ctx.Request.MultipartForm != nil {
		utils.Debug("Multipart form fields:")
		for key, values := range ctx.Request.MultipartForm.Value {
			utils.Debug("  %s: %v", key, values)
		}
	} else {
		utils.Debug("MultipartForm is nil")
	}

	// 绑定请求参数
	var req types.ChunkUploadRequest
	if err := ctx.ShouldBindWith(&req, binding.Form); err != nil {
		utils.Error("Failed to bind request data: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 获取上传的分片文件
	chunkFile, err := ctx.FormFile("chunk")
	if err != nil {
		utils.Error("Failed to get chunk file: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Failed to get chunk file"})
		return
	}

	// 保存分片到临时目录
	// 创建用户临时目录
	userTempDir := filepath.Join(c.uploadPath, "temp", fmt.Sprintf("user_%d", userIDValue.(uint)))
	err = os.MkdirAll(userTempDir, os.ModePerm)
	if err != nil {
		utils.Error("Failed to create user temp directory: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create temp directory"})
		return
	}

	// 检查ChunkIndex是否为空
	if req.ChunkIndex == nil {
		utils.Error("ChunkIndex is required")
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ChunkIndex is required"})
		return
	}

	// 生成分片文件路径
	chunkPath := filepath.Join(userTempDir, fmt.Sprintf("session_%d_chunk_%d", req.SessionID, *req.ChunkIndex))

	// 调用服务层处理分片上传
	err = c.uploadService.UploadChunk(
		req.SessionID,
		*req.ChunkIndex,
		chunkPath,
		int64(chunkFile.Size),
		req.ChunkMD5,
	)
	if err != nil {
		utils.Error("Failed to upload chunk: %v", err)
		// 出错时清理已保存的分片文件
		_ = os.Remove(chunkPath)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 返回成功响应
	response := types.ChunkUploadResponse{
		Success: true,
		Message: "分片上传成功",
	}
	ctx.JSON(http.StatusOK, response)
}

// CompleteUpload 完成上传
// @Summary 完成上传
// @Description 合并分片并创建文件记录
// @Tags files
// @Accept json
// @Produce json
// @Param request body types.UploadCompleteRequest true "完成上传请求"
// @Success 200 {object} types.UploadCompleteResponse
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /files/upload/complete [post]
func (c *FileController) CompleteUpload(ctx *gin.Context) {
	utils.Debug("Handling upload complete request")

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

	// 绑定请求参数
	var req types.UploadCompleteRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Error("Failed to bind request data: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 调用服务层完成上传
	file, err := c.uploadService.CompleteUpload(req.SessionID, req.FolderID, userID, c.uploadPath)
	if err != nil {
		utils.Error("Failed to complete upload: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 返回成功响应
	response := types.UploadCompleteResponse{
		Success: true,
		FileID:  file.ID,
		Message: "上传完成",
	}
	ctx.JSON(http.StatusOK, response)
}

// GetUploadProgress 获取上传进度
// @Summary 获取上传进度
// @Description 获取指定上传会话的上传进度
// @Tags files
// @Produce json
// @Param session_id path int true "上传会话ID"
// @Success 200 {object} types.UploadProgressResponse
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /files/upload/progress/{session_id} [get]
func (c *FileController) GetUploadProgress(ctx *gin.Context) {
	utils.Debug("Handling upload progress request")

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

	// 获取会话ID参数
	sessionID, err := strconv.ParseUint(ctx.Param("session_id"), 10, 32)
	if err != nil {
		utils.Error("Invalid session ID: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Invalid session ID"})
		return
	}

	// 获取上传会话
	session, err := models.GetUploadSessionByID(c.uploadService.Db, uint(sessionID))
	if err != nil {
		utils.Error("Failed to get upload session: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get upload session"})
		return
	}
	// 验证会话是否属于当前用户
	if session.UserID != userID {
		utils.Error("User %d does not have permission to access session %d", userID, sessionID)
		ctx.JSON(http.StatusForbidden, gin.H{"error": "Forbidden"})
		return
	}

	missingChunks, err := c.uploadService.GetMissingChunks(session.ID)
	if err != nil {
		utils.Error("Failed to get missing chunks: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get missing chunks"})
		return
	}

	// 计算进度百分比
	progress := 0
	if session.ChunkCount > 0 {
		progress = int(float64(session.UploadedChunks) / float64(session.ChunkCount) * 100)
	}

	// 构造响应
	response := types.UploadProgressResponse{
		SessionID:      session.ID,
		FileName:       session.FileName,
		FileSize:       session.FileSize,
		UploadedChunks: session.UploadedChunks,
		MissingChunks:  missingChunks,
		ChunkCount:     session.ChunkCount,
		Progress:       progress,
		Status:         session.Status,
	}

	ctx.JSON(http.StatusOK, response)
}
