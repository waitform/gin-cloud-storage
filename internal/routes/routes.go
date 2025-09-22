package routes

import (
	"gin-cloud-storage/internal/middleware"

	"github.com/gin-gonic/gin"

	"gin-cloud-storage/internal/controllers"
)

// SetupRoutes 设置路由
func SetupRoutes(
	r *gin.Engine,
	folderController *controllers.FolderController,
	fileController *controllers.FileController,
	userController *controllers.UserController,
) {
	// 用户相关路由（无需认证）
	userGroup := r.Group("/api/v1/users")
	{
		userGroup.POST("/register", userController.Register)
		userGroup.POST("/login", userController.Login)
		userGroup.GET("/captcha", userController.GetCaptcha)
	}

	// 需要认证的路由组
	authGroup := r.Group("/api/v1")
	authGroup.Use(middleware.JWTAuthMiddleware())
	{
		// 用户相关路由
		userGroup := authGroup.Group("/users")
		{
			userGroup.GET("/info", userController.GetUserInfo)
		}

		// 文件夹相关路由
		folderGroup := authGroup.Group("/folders")
		{
			folderGroup.GET("/root", folderController.GetRootFolders)
			folderGroup.GET("/:id", folderController.GetFolder)
			folderGroup.POST("/", folderController.CreateFolder)
		}

		// 文件相关路由
		fileGroup := authGroup.Group("/files")
		{
			fileGroup.POST("/upload", fileController.UploadFiles)
			fileGroup.GET("/:id/download", fileController.DownloadFile)
		}

	}
}
