package main

import (
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http/httptest"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"gin-cloud-storage/configs"
	"gin-cloud-storage/internal/controllers"
	"gin-cloud-storage/internal/database"
	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"
)

var (
	db               *database.Database
	config           *configs.Config
	folderService    *services.FolderService
	fileService      *services.FileService
	folderController *controllers.FolderController
	fileController   *controllers.FileController
)

func initApp() {
	// 加载配置
	config = configs.LoadConfig()

	// 初始化日志
	if err := utils.InitLogger(); err != nil {
		log.Fatal("Failed to initialize logger:", err)
	}
	utils.Info("Application starting...")

	// 初始化数据库
	var err error
	db, err = database.NewDatabase(config)
	if err != nil {
		utils.Error("Failed to initialize database: %v", err)
		log.Fatal("Failed to initialize database:", err)
	}
	utils.Info("Database initialized successfully")

	// 初始化服务
	folderService = services.NewFolderService(db.DB)
	fileService = services.NewFileService(db.DB)

	// 初始化控制器
	folderController = controllers.NewFolderController(folderService)
	fileController = controllers.NewFileController(fileService, folderService)

	// 创建测试数据
	db.SetupTestData()
	utils.Info("Test data setup completed")
}

func setupRoutes(r *gin.Engine) {
	// 文件夹相关路由
	folderGroup := r.Group("/api/folders")
	{
		folderGroup.GET("/root", folderController.GetRootFolders)
		folderGroup.GET("/:id", folderController.GetFolder)
		folderGroup.POST("/", folderController.CreateFolder)
	}

	// 文件相关路由
	fileGroup := r.Group("/api/files")
	{
		fileGroup.POST("/upload", fileController.UploadFile)
		fileGroup.GET("/:id/download", fileController.DownloadFile)
	}
}

func main() {
	initApp()
	testServiceFunctions()
}

// testServiceFunctions 用于测试服务层函数
func testServiceFunctions() {
	utils.Info("Starting service layer function tests...")

	// 获取测试用户
	var user models.User
	if err := db.DB.Where("username = ?", "testuser").First(&user).Error; err != nil {
		utils.Error("Failed to get test user: %v", err)
		return
	}
	utils.Info("Test user retrieved: ID=%d, Username=%s", user.ID, user.Username)

	// 测试创建文件夹
	folder, err := folderService.CreateFolder("Test Folder", nil, user.ID)
	if err != nil {
		utils.Error("Failed to create folder: %v", err)
		return
	}
	utils.Info("Folder created: ID=%d, Name=%s", folder.ID, folder.Name)

	// 测试获取根文件夹
	rootFolders, err := folderService.GetRootFolders(user.ID)
	if err != nil {
		utils.Error("Failed to get root folders: %v", err)
		return
	}
	utils.Info("Retrieved %d root folders", len(rootFolders))

	// 创建一个测试文件用于上传测试
	testFileName := fmt.Sprintf("%s.txt", uuid.New().String())
	testContent := "This is a test file for service layer testing."

	// 创建multipart表单数据来模拟文件上传
	body := new(strings.Builder)
	writer := multipart.NewWriter(body)

	// 创建表单文件字段
	part, err := writer.CreateFormFile("file", testFileName)
	if err != nil {
		utils.Error("Failed to create form file: %v", err)
		writer.Close()
		return
	}

	// 写入文件内容
	_, err = io.WriteString(part, testContent)
	if err != nil {
		utils.Error("Failed to write test content: %v", err)
		writer.Close()
		return
	}

	// 关闭multipart writer
	writer.Close()

	// 创建一个模拟的HTTP请求来获取multipart.FileHeader
	req := httptest.NewRequest("POST", "/", strings.NewReader(body.String()))
	req.Header.Set("Content-Type", writer.FormDataContentType())

	// 解析multipart表单
	err = req.ParseMultipartForm(10 << 20) // 10 MB
	if err != nil {
		utils.Error("Failed to parse multipart form: %v", err)
		return
	}

	// 获取文件头
	fileHeader := req.MultipartForm.File["file"][0]

	// 测试文件上传服务
	uploadedFile, err := fileService.UploadFile(fileHeader, folder.ID, user.ID)
	if err != nil {
		utils.Error("Failed to upload file: %v", err)
		return
	}
	utils.Info("File uploaded successfully: ID=%d, Name=%s, Path=%s",
		uploadedFile.ID, uploadedFile.Name, uploadedFile.Path)

	// 测试获取文件
	retrievedFile, err := fileService.GetFileByID(uploadedFile.ID, user.ID)
	if err != nil {
		utils.Error("Failed to get file by ID: %v", err)
		return
	}
	utils.Info("File retrieved successfully: ID=%d, Name=%s",
		retrievedFile.ID, retrievedFile.Name)

	utils.Info("Service layer function tests completed")
}
