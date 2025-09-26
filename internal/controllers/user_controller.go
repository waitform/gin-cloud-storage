package controllers

import (
	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// UserDTO 用于API响应的用户数据传输对象
type UserDTO struct {
	ID           uint      `json:"id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Username     string    `json:"username"`
	StorageQuota int64     `json:"storage_quota"`
	StorageUsed  int64     `json:"storage_used"`
}

// ToUserDTO 将User模型转换为DTO
func ToUserDTO(user *models.User) *UserDTO {
	return &UserDTO{
		ID:           user.ID,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
		Username:     user.Username,
		StorageQuota: user.StorageQuota,
		StorageUsed:  user.StorageUsed,
	}
}

type UserController struct {
	userService *services.UserService
	captcha     *utils.Captcha
}

func NewUserController(userService *services.UserService, captcha *utils.Captcha) *UserController {
	return &UserController{
		userService: userService,
		captcha:     captcha,
	}
}

// Register 用户注册
func (c *UserController) Register(ctx *gin.Context) {
	utils.Debug("Handling register request")

	var req struct {
		Username  string `json:"username" binding:"required"`
		Password  string `json:"password" binding:"required"`
		CaptchaID string `json:"captcha_id" binding:"required"`
		Captcha   string `json:"captcha" binding:"required"`
	}

	// 绑定JSON数据
	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Warn("Invalid request data for register: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 验证验证码
	if !c.captcha.Verify(req.CaptchaID, req.Captcha) {
		utils.Warn("Captcha verification failed for user registration: %s", req.Username)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "验证码错误"})
		return
	}

	// 注册用户
	if err := c.userService.RegisterUser(req.Username, req.Password); err != nil {
		utils.Error("Failed to register user: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	utils.Info("User registered successfully: %s", req.Username)
	ctx.JSON(http.StatusCreated, gin.H{"message": "用户注册成功"})
}

// Login 用户登录
func (c *UserController) Login(ctx *gin.Context) {
	utils.Debug("Handling login request")

	var req struct {
		Username  string `json:"username" binding:"required"`
		Password  string `json:"password" binding:"required"`
		CaptchaID string `json:"captcha_id" binding:"required"`
		Captcha   string `json:"captcha" binding:"required"`
	}

	// 绑定JSON数据
	if err := ctx.ShouldBindJSON(&req); err != nil {
		utils.Warn("Invalid request data for login: %v", err)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 验证验证码
	if !c.captcha.Verify(req.CaptchaID, req.Captcha) {
		utils.Warn("Captcha verification failed for user login: %s", req.Username)
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "验证码错误"})
		return
	}

	// 用户登录
	user, err := c.userService.LoginUser(req.Username, req.Password)
	if err != nil {
		utils.Error("Failed to login user: %v", err)
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码错误"})
		return
	}

	// 生成JWT token
	token, err := utils.GenerateToken(user.ID, user.Username)
	if err != nil {
		utils.Error("Failed to generate token for user: %s, error: %v", user.Username, err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "无法生成访问令牌"})
		return
	}

	utils.Info("User login successful: %s", req.Username)
	ctx.JSON(http.StatusOK, gin.H{
		"message": "登录成功",
		"token":   token,
		"user":    ToUserDTO(user),
	})
}

// GetUserInfo 获取用户信息
func (c *UserController) GetUserInfo(ctx *gin.Context) {
	utils.Debug("Handling get user info request")

	// 从上下文中获取用户ID
	userID, exists := ctx.Get("user_id")
	if !exists {
		utils.Warn("User ID not found in context")
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "无法获取用户信息"})
		return
	}

	// 获取用户信息
	user, err := c.userService.GetUserInfo(userID.(uint))
	if err != nil {
		utils.Error("Failed to get user info: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "无法获取用户信息"})
		return
	}

	utils.Info("Returning user info for user ID: %d", userID)
	ctx.JSON(http.StatusOK, ToUserDTO(user))
}

// GetCaptcha 获取验证码
func (c *UserController) GetCaptcha(ctx *gin.Context) {
	utils.Debug("Handling captcha request")

	// 生成验证码
	id, b64s, _, err := c.captcha.Generate()
	if err != nil {
		utils.Error("Failed to generate captcha: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "无法生成验证码"})
		return
	}

	utils.Info("Captcha generated successfully")
	ctx.JSON(http.StatusOK, gin.H{
		"captcha_id":    id,
		"captcha_image": b64s,
	})
}
