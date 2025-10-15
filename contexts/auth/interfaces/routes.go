package interfaces

import (
	"moeserver/contexts/auth/application"

	"github.com/gin-gonic/gin"
)

// AuthRoutes 认证路由配置
type AuthRoutes struct {
	handler *AuthHandler
}

// NewAuthRoutes 创建认证路由
func NewAuthRoutes(authService *application.AuthService, sessionService *application.SessionService) *AuthRoutes {
	return &AuthRoutes{
		handler: NewAuthHandler(authService, sessionService),
	}
}

// RegisterRoutes 注册路由
func (r *AuthRoutes) RegisterRoutes(router *gin.RouterGroup) {
	// 公开路由（不需要认证）
	public := router.Group("/auth")
	{
		public.POST("/login", r.handler.Login)
	}

	// 需要认证的路由
	protected := router.Group("/auth")
	// 这里需要添加认证中间件，暂时省略
	// protected.Use(authMiddleware)
	{
		protected.POST("/logout", r.handler.Logout)
		protected.GET("/validate", r.handler.ValidateSession)
		protected.POST("/refresh", r.handler.RefreshSession)
		protected.GET("/users/:userID/sessions", r.handler.GetUserSessions)
		protected.DELETE("/users/:userID/sessions", r.handler.InvalidateUserSessions)
	}
}