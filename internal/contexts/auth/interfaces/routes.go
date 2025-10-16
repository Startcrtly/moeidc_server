package interfaces

import (
	"moeserver/internal/contexts/auth/application"
	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/totp"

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
	totpService totp.TOTPService,
	logger logging.Logger,
	permissionHelper *RBACPermissionHelper,
) *AuthRoutes {
	authMiddleware := NewAuthMiddleware(authService)

	// 如果权限检查器为nil，创建一个默认的（无权限检查）
	if permissionHelper == nil {
		permissionHelper = NewRBACPermissionHelper(nil)
	}

	return &AuthRoutes{
		handler:        NewAuthHandler(authService, sessionService),
		totpRoutes:     NewTOTPRoutes(totpAuthService, totpService, logger, authMiddleware, permissionHelper),
		authMiddleware: authMiddleware,
	}
}

// NewAuthRoutesWithDefaults 创建带默认权限检查器的认证路由（向后兼容）
func NewAuthRoutesWithDefaults(
	authService *application.AuthService,
	sessionService *application.SessionService,
	totpAuthService *application.TOTPAuthService,
	totpService totp.TOTPService,
	logger logging.Logger,
) *AuthRoutes {
	return NewAuthRoutes(authService, sessionService, totpAuthService, totpService, logger, nil)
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
