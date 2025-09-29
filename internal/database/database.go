package database

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gin-cloud-storage/configs"
	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/utils"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type Database struct {
	DB *gorm.DB
}

// NewDatabase 创建新的数据库连接
func NewDatabase(config *configs.Config) (*Database, error) {
	utils.Debug("Initializing database connection")

	var db *gorm.DB
	var err error

	// 只支持MySQL
	utils.Info("Connecting to MySQL database")

	// 添加重试机制，最多尝试30次，每次间隔2秒
	for i := 0; i < 30; i++ {
		db, err = gorm.Open(mysql.Open(config.Database.DSN), &gorm.Config{})
		if err == nil {
			break
		}

		utils.Warn("Failed to connect to database (attempt %d): %v. Retrying in 2 seconds...", i+1, err)
		time.Sleep(2 * time.Second)
	}

	if err != nil {
		utils.Error("Failed to connect to database after 30 attempts: %v", err)
		return nil, err
	}

	utils.Info("Database connection established successfully")
	// 删除 Share 表
	db.Migrator().DropTable(&models.Share{})

	// 自动迁移数据库结构
	utils.Debug("Running auto migration for database")
	if err := db.AutoMigrate(
		&models.User{}, 
		&models.Folder{}, 
		&models.File{}, 
		&models.Share{},
		&models.UploadSession{},
		&models.UploadChunk{}); err != nil {
		utils.Error("Failed to auto migrate database: %v", err)
		return nil, err
	}
	utils.Info("Database auto migration completed")

	// 确保上传目录存在
	utils.Debug("Ensuring upload directory exists")
	uploadPath := config.Storage.UploadPath
	if uploadPath == "" {
		// 如果没有设置upload_path，使用默认值
		uploadPath = "uploads"
	}

	// 处理docker配置中的路径格式
	if strings.Contains(config.Storage.UserDirPattern, "{userID}") {
		// docker配置格式，提取基础路径
		parts := strings.Split(config.Storage.UserDirPattern, "/")
		if len(parts) > 1 {
			uploadPath = parts[0] // 取第一个部分作为基础路径
		}
	}

	if err := os.MkdirAll(uploadPath, os.ModePerm); err != nil {
		utils.Warn("Failed to create upload directory: %v", err)
	}

	return &Database{DB: db}, nil
}

// Close 关闭数据库连接
func (d *Database) Close() error {
	sqlDB, err := d.DB.DB()
	if err != nil {
		utils.Error("Failed to get database SQL instance: %v", err)
		return err
	}
	if err := sqlDB.Close(); err != nil {
		utils.Error("Failed to close database connection: %v", err)
		return err
	}
	utils.Info("Database connection closed successfully")
	return nil
}

// SetupTestData 创建测试数据
func (d *Database) SetupTestData() {
	utils.Debug("Setting up test data")

	// 获取默认配额配置
	config := configs.GetConfig()
	defaultQuota, err := parseQuota(config.Storage.DefaultQuota)
	if err != nil {
		defaultQuota = 1073741824 // 默认1GB
	}

	// 创建或获取测试用户
	user := &models.User{
		Username:     "testuser",
		Password:     "password",
		StorageQuota: defaultQuota,
		StorageUsed:  0,
	}

	result := d.DB.Where("username = ?", user.Username).FirstOrCreate(user)
	if result.Error != nil {
		utils.Error("Failed to create or find test user: %v", result.Error)
	} else if result.RowsAffected > 0 {
		utils.Info("Test user created successfully")
	} else {
		utils.Info("Test user already exists")
	}
	//创建用户根目录
	folder, err := models.CreateRootFolderForUser(d.DB, user.ID)
	if err != nil {
		utils.Error("Failed to create root folder for test user: %v", err)
	}
	utils.Debug("folder_id: %d created successfully", folder.ID)

	// 为测试用户创建本地用户目录
	utils.Debug("Creating user directory for test user")
	userDir := filepath.Join(config.Storage.UploadPath, fmt.Sprintf("user_%d", user.ID))
	if err := os.MkdirAll(userDir, os.ModePerm); err != nil {
		utils.Warn("Failed to create user directory: %v", err)
	}
}

func parseQuota(quotaStr string) (int64, error) {
	return strconv.ParseInt(quotaStr, 10, 64)
}
