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
	shareController *controllers.ShareController,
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
			folderGroup.PUT("/:id/move", folderController.MoveFolder)
		}

		// 文件相关路由
		fileGroup := authGroup.Group("/files")
		{
			fileGroup.POST("/upload", fileController.UploadFiles)
			fileGroup.GET("/:id/download", fileController.DownloadFile)
			fileGroup.DELETE("/:id", fileController.DeleteFile)

			// 断点续传相关路由
			fileGroup.POST("/upload/prepare", fileController.PrepareUpload)
			fileGroup.POST("/upload/chunk", fileController.UploadChunk)
			fileGroup.POST("/upload/complete", fileController.CompleteUpload)
			fileGroup.GET("/upload/progress/:session_id", fileController.GetUploadProgress)
		}

		// 分享相关路由
		shareGroup := authGroup.Group("/shares")
		{
			shareGroup.POST("/", shareController.CreateShare)
			shareGroup.GET("/:id", shareController.GetShareByID)
			shareGroup.GET("/my", shareController.GetMyShares)
			shareGroup.DELETE("/:id", shareController.DeleteShare)
			shareGroup.POST("/:id/cancel", shareController.CancelShare)
		}
	}

	// 公开的分享路由（无需认证）
	sharePublicGroup := r.Group("/api/v1/shares")
	{

		sharePublicGroup.POST("/token/:token/verify", shareController.ValidateSharePassword)

		// 使用中间件保护的下载路由
		shareAuthloadGroup := sharePublicGroup.Group("/token/:token")
		shareAuthMiddleware := middleware.NewShareAuthMiddleware(shareController.ShareService)
		shareAuthloadGroup.Use(shareAuthMiddleware.ValidateShareToken())
		{
			shareAuthloadGroup.GET("", shareController.GetShareByToken)
			shareAuthloadGroup.GET("/download", shareController.DownloadSharedFile)
		}
	}
}
