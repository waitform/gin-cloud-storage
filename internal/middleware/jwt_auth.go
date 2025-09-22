package middleware

import (
	"gin-cloud-storage/internal/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// JWTAuthMiddleware JWT认证中间件
func JWTAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从请求头中获取Authorization字段
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			utils.Warn("Missing authorization header")
			c.JSON(http.StatusUnauthorized, gin.H{"error": "缺少访问令牌"})
			c.Abort()
			return
		}

		// 检查Bearer前缀
		authParts := strings.Split(authHeader, " ")
		if len(authParts) != 2 || authParts[0] != "Bearer" {
			utils.Warn("Invalid authorization header format")
			c.JSON(http.StatusUnauthorized, gin.H{"error": "访问令牌格式不正确"})
			c.Abort()
			return
		}

		// 解析token
		tokenString := authParts[1]
		claims, err := utils.ParseToken(tokenString)
		if err != nil {
			utils.Warn("Invalid token: %v", err)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "无效的访问令牌"})
			c.Abort()
			return
		}

		// 将用户信息存储到上下文中
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		
		utils.Debug("User authenticated: ID=%d, Username=%s", claims.UserID, claims.Username)
		
		// 继续处理请求
		c.Next()
	}
}