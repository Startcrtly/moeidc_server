package http

import (
	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// AuthRoutes 认证路由配置
type AuthRoutes struct {
	handler           *AuthHandler
	middlewareManager *MiddlewareManager
}

// NewAuthRoutes 创建认证路由
func NewAuthRoutes(logger logging.Logger, authService *application.AuthService, middlewareManager *MiddlewareManager) *AuthRoutes {
	return &AuthRoutes{
		handler:           NewAuthHandler(logger, authService),
		middlewareManager: middlewareManager,
	}
}

// RegisterRoutes 注册路由
func (r *AuthRoutes) RegisterRoutes(router *gin.RouterGroup) {
	// 公开路由（不需要认证）
	public := router.Group("/auth")
	{
		public.POST("/register", r.handler.Register)
		public.POST("/login", r.handler.Login)
	}

	// 需要认证的路由
	protected := router.Group("/auth")
	// 添加认证中间件
	protected.Use(r.middlewareManager.GetAuthMiddleware())
	{
		protected.POST("/logout", r.handler.Logout)
		protected.GET("/profile", r.handler.GetProfile)
		protected.POST("/refresh", r.handler.RefreshSession)
	}
}
