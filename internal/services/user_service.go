// UserService 用户服务结构体，负责处理用户相关的业务逻辑
package services

import (
	"errors"
	"fmt"
	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/utils"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// UserService 用户服务结构体
type UserService struct {
	db             *gorm.DB // 数据库连接实例
	storageService *StorageService
}

// NewUserService 创建新的UserService实例
// 参数: db - 数据库连接实例
// 返回: *UserService - 用户服务实例
func NewUserService(db *gorm.DB, storageService *StorageService) *UserService {
	utils.Info("Creating new UserService instance")
	return &UserService{db: db, storageService: storageService}
}

// RegisterUser 用户注册功能
// 参数:
//
//	username - 用户名
//	password - 明文密码
//
// 返回: error - 注册过程中可能发生的错误
func (s *UserService) RegisterUser(username string, password string) error {
	utils.Info("Attempting to register user: %s", username)

	// 检查用户是否已存在
	_, err := models.GetUserByUsername(s.db, username)
	if err == nil {
		utils.Warn("Registration failed: user already exists: %s", username)
		return errors.New("用户已存在")
	}

	// 如果不是"记录未找到"错误，则返回该错误
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		utils.Error("Registration failed: database error when checking user existence: %v", err)
		return err
	}

	// 对密码进行哈希处理
	utils.Debug("Hashing password for user: %s", username)
	pwd, err := HashPassword(password)
	if err != nil {
		utils.Error("Registration failed: failed to hash password for user %s: %v", username, err)
		return err
	}

	// 创建新用户
	utils.Debug("Creating new user in database: %s", username)
	user := &models.User{
		Username: username,
		Password: pwd,
	}

	err = models.CreateUser(s.db, user)

	if err != nil {
		utils.Error("Registration failed: failed to create user %s in database: %v", username, err)
		return err
	}

	// 为新用户创建根目录
	if err := s.createRootFolderForUser(user); err != nil {
		utils.Error("Failed to create root folder for user %s: %v", username, err)
		return fmt.Errorf("failed to create root folder: %v", err)
	}

	utils.Info("User registered successfully: %s", username)
	return nil
}

// createRootFolderForUser 为用户创建根目录
func (s *UserService) createRootFolderForUser(user *models.User) error {
	utils.Info("Creating root folder for user ID: %d", user.ID)

	// 使用DAO层方法创建根目录
	rootFolder, err := models.CreateRootFolderForUser(s.db, user.ID)
	if err != nil {
		return err
	}

	// 根据配置创建用户物理目录
	if err := s.storageService.CreateUserStorage(user.ID); err != nil {
		utils.Error("Failed to create user storage: %v", err)
		return err
	}

	utils.Info("Root folder created successfully for user ID: %d, folder ID: %d", user.ID, rootFolder.ID)
	return nil
}

// LoginUser 用户登录功能
// 参数:
//
//	username - 用户名
//	password - 明文密码
//
// 返回:
//
//	*models.User - 登录成功的用户信息
//	error - 登录过程中可能发生的错误
func (s *UserService) LoginUser(username string, password string) (*models.User, error) {
	utils.Info("User login attempt: %s", username)

	// 根据用户名获取用户信息
	utils.Debug("Retrieving user from database: %s", username)
	user, err := models.GetUserByUsername(s.db, username)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.Warn("Login failed: user not found: %s", username)
		} else {
			utils.Error("Login failed: database error when retrieving user %s: %v", username, err)
		}
		return nil, err
	}

	// 验证密码是否正确
	utils.Debug("Verifying password for user: %s", username)
	if !CheckPasswordHash(password, user.Password) {
		utils.Warn("Login failed: incorrect password for user: %s", username)
		return nil, errors.New("密码错误")
	}

	// 登录成功，返回用户信息
	utils.Info("User login successful: %s", username)
	return user, nil
}

// GetUserInfo 获取用户信息
// 参数:
//
//	userID - 用户ID
//
// 返回:
//
//	*models.User - 用户信息
//	error - 获取过程中可能发生的错误
func (s *UserService) GetUserInfo(userID uint) (*models.User, error) {
	utils.Info("Retrieving user info for user ID: %d", userID)

	user, err := models.GetUserByID(s.db, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			utils.Warn("User not found for ID: %d", userID)
		} else {
			utils.Error("Database error when retrieving user %d: %v", userID, err)
		}
		return nil, err
	}

	utils.Info("User info retrieved successfully for user ID: %d", userID)
	return user, nil
}

// HashPassword 对密码进行哈希处理
// 参数: password - 明文密码
// 返回:
//
//	string - 哈希后的密码
//	error - 哈希过程中可能发生的错误
func HashPassword(password string) (string, error) {
	utils.Debug("Hashing password with bcrypt")
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		utils.Error("Failed to hash password: %v", err)
		return "", err
	}
	return string(bytes), err
}

// CheckPasswordHash 验证密码哈希值是否匹配
// 参数:
//
//	password - 明文密码
//	hash - 哈希后的密码
//
// 返回: bool - 密码是否匹配
func CheckPasswordHash(password, hash string) bool {
	utils.Debug("Checking password hash")
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if err != nil {
		utils.Debug("Password hash check failed: %v", err)
	}
	return err == nil
}