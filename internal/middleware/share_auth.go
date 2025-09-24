package middleware

import (
	"gin-cloud-storage/internal/services"
	"gin-cloud-storage/internal/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ShareAuthMiddleware 分享令牌验证中间件
type ShareAuthMiddleware struct {
	ShareService *services.ShareService
}

// NewShareAuthMiddleware 创建分享令牌验证中间件实例
func NewShareAuthMiddleware(shareService *services.ShareService) *ShareAuthMiddleware {
	return &ShareAuthMiddleware{
		ShareService: shareService,
	}
}

// ValidateShareToken 验证分享令牌的中间件方法
func (m *ShareAuthMiddleware) ValidateShareToken() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// 获取分享Token
		token := ctx.Param("token")
		if token == "" {
			utils.Warn("Token parameter is required")
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "Token参数不能为空"})
			ctx.Abort()
			return
		}

		// 获取临时访问令牌（从请求头或查询参数中）
		shareToken := ctx.Query("share_token")
		if shareToken == "" {
			shareToken = ctx.GetHeader("Share-Token")
		}

		if shareToken == "" {
			utils.Warn("Share token is required for token: %s", token)
			// 重定向到验证界面
			ctx.Redirect(http.StatusFound, "/api/v1/shares/token/"+token+"/verify")
			ctx.Abort()
			return
		}

		// 解析并验证分享JWT临时令牌
		claims, err := utils.ParseShareToken(shareToken)
		if err != nil {
			utils.Warn("Invalid or expired share token: %s, error: %v", shareToken, err)
			// 重定向到验证界面
			ctx.Redirect(http.StatusFound, "/api/v1/shares/token/"+token+"/verify")
			ctx.Abort()
			return
		}

		// 验证令牌中的token与请求的token是否匹配
		if claims.Token != token {
			utils.Warn("Share token mismatch: %s", shareToken)
			// 重定向到验证界面
			ctx.Redirect(http.StatusFound, "/api/v1/shares/token/"+token+"/verify")
			ctx.Abort()
			return
		}

		// 获取分享信息
		share, err := m.ShareService.GetShareByToken(token)
		if err != nil {
			utils.Error("Failed to get share by token %s: %v", token, err)
			ctx.JSON(http.StatusNotFound, gin.H{"error": "分享不存在或已失效"})
			ctx.Abort()
			return
		}

		// 验证令牌中的分享ID与请求的分享ID是否匹配
		if claims.ShareID != share.ID {
			utils.Warn("Share ID mismatch in share token: %s", shareToken)
			// 重定向到验证界面
			ctx.Redirect(http.StatusFound, "/api/v1/shares/token/"+token+"/verify")
			ctx.Abort()
			return
		}

		// 将分享信息存储到上下文中
		ctx.Set("share", share)

		// 继续处理请求
		ctx.Next()
	}
}