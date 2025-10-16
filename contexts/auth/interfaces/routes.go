package interfaces

import (
	"moeserver/contexts/auth/application"

	"github.com/gin-gonic/gin"
)

// AuthRoutes 认证路由配置
type AuthRoutes struct {
	handler        *AuthHandler
	totpRoutes     *TOTPRoutes
	authMiddleware *AuthMiddleware
}

// NewAuthRoutes 创建认证路由
func NewAuthRoutes(
	authService *application.AuthService,
	sessionService *application.SessionService,
	totpAuthService *application.TOTPAuthService,
) *AuthRoutes {
	authMiddleware := NewAuthMiddleware(authService)
	return &AuthRoutes{
		handler:        NewAuthHandler(authService, sessionService),
		totpRoutes:     NewTOTPRoutes(totpAuthService, authMiddleware),
		authMiddleware: authMiddleware,
	}
}

// RegisterRoutes 注册路由
func (r *AuthRoutes) RegisterRoutes(router *gin.RouterGroup) {
	// API版本控制
	api := router.Group("/api")

	// 公开路由（不需要认证）
	public := api.Group("/v1/auth")
	{
		public.POST("/login", r.handler.Login)
	}

	// 需要认证的路由
	protected := api.Group("/v1/auth")
	protected.Use(r.authMiddleware.RequireAuth())
	{
		protected.POST("/logout", r.handler.Logout)
		protected.GET("/validate", r.handler.ValidateSession)
		protected.POST("/refresh", r.handler.RefreshSession)
		protected.GET("/users/:userID/sessions", r.handler.GetUserSessions)
		protected.DELETE("/users/:userID/sessions", r.handler.InvalidateUserSessions)
	}

	// 注册TOTP相关路由
	r.totpRoutes.RegisterRoutes(api)

	// 如果需要管理员路由，可以单独注册
	// r.totpRoutes.RegisterAdminRoutes(api)
}
