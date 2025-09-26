package main

import (
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
	base64Captcha "github.com/mojocn/base64Captcha"

	"gin-cloud-storage/configs"
	"gin-cloud-storage/internal/controllers"
	"gin-cloud-storage/internal/database"
	"gin-cloud-storage/internal/routes"
	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"
)

var (
	db               *database.Database
	config           *configs.Config
	folderService    *services.FolderService
	fileService      *services.FileService
	userService      *services.UserService
	shareService     *services.ShareService
	storageService   *services.StorageService
	uploadService    *services.UploadService
	folderController *controllers.FolderController
	fileController   *controllers.FileController
	userController   *controllers.UserController
	shareController  *controllers.ShareController
	redisClient      *utils.RedisClient // Redis客户端实例
	captchaStore     *utils.RedisStore  // 验证码存储实例
	captcha          *utils.Captcha     // 验证码实例
)

func main() {
	// 初始化应用
	initApp()

	// 设置并启动服务器
	setupAndRunServer()
}

// initApp 初始化应用
func initApp() {
	config, _ = configs.LoadConfig()
	initLogger()
	initRedis()
	initDatabase()
	initServices()
	initCaptcha()
	initControllers()
	initTestData()
}

// initLogger 初始化日志
func initLogger() {
	if err := utils.InitLogger(); err != nil {
		log.Fatal("Failed to initialize logger:", err)
	}
	utils.Info("Application starting...")
}

// initRedis 初始化Redis客户端
func initRedis() {
	// 检查是否配置了Redis
	if config.Redis.Addr == "" {
		utils.Info("Redis not configured, skipping initialization")
		return
	}

	// 初始化Redis
	redisConfig := utils.RedisConfig{
		Addr:     config.Redis.Addr,
		Password: config.Redis.Password,
		DB:       config.Redis.DB,
	}

	var err error
	redisClient, err = utils.NewRedisClient(redisConfig)
	if err != nil {
		utils.Error("Failed to initialize Redis: %v", err)
		return
	}

	utils.Info("Redis initialized successfully at %s", config.Redis.Addr)
}

// initDatabase 初始化数据库
func initDatabase() {
	var err error
	db, err = database.NewDatabase(config)
	if err != nil {
		utils.Error("Failed to initialize database: %v", err)
		log.Fatal("Failed to initialize database:", err)
	}
	utils.Info("Database initialized successfully")
}

// initServices 初始化服务
func initServices() {
	// 初始化文件夹服务
	folderService = services.NewFolderService(db.DB)
	//初始化存储服务
	storageService = services.NewStorageService()
	// 初始化文件服务
	fileService = services.NewFileService(db.DB, storageService)

	// 初始化用户服务
	userService = services.NewUserService(db.DB, storageService)

	// 初始化分享服务
	shareService = services.NewShareService(db.DB)
	// 初始化上传服务
	uploadService = services.NewUploadService(db.DB, config.Storage.ChunkSize)
}

// initCaptcha 初始化验证码
func initCaptcha() {
	// 如果Redis已初始化，则使用Redis存储，否则使用内存存储
	if redisClient != nil {
		captchaStore = utils.NewRedisStore(redisClient.GetClient())
		captcha = utils.NewCaptcha(captchaStore)
		utils.Info("Captcha initialized with Redis store")
	} else {
		captcha = utils.NewCaptcha(base64Captcha.DefaultMemStore)
		utils.Info("Captcha initialized with memory store")
	}
}

// initControllers 初始化控制器
func initControllers() {
	folderController = controllers.NewFolderController(folderService)
	storageService = services.NewStorageService()
	uploadpath := config.Storage.UploadPath
	fileController = controllers.NewFileController(fileService, folderService, storageService, uploadService, uploadpath)
	userController = controllers.NewUserController(userService, captcha)
	shareController = controllers.NewShareController(db.DB, shareService, fileService, redisClient)
}

// initTestData 初始化测试数据
func initTestData() {
	db.SetupTestData()
	utils.Info("Test data setup completed")
}

// setupAndRunServer 设置并启动服务器
func setupAndRunServer() {
	// 设置Gin模式
	gin.SetMode(config.Server.Mode)

	// 创建Gin引擎
	r := gin.New()

	// 添加恢复中间件（使用自定义日志记录器）
	r.Use(gin.Recovery())

	// 设置路由
	routes.SetupRoutes(r, folderController, fileController, userController, shareController)

	// 启动服务器
	addr := fmt.Sprintf(":%s", config.Server.Port)
	utils.Info("Server starting on port %s", config.Server.Port)
	if err := r.Run(addr); err != nil {
		utils.Error("Failed to start server: %v", err)
		log.Fatal("Failed to start server:", err)
	}
}
