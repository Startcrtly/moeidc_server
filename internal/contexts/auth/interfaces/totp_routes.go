package interfaces

import (
	"moeserver/internal/contexts/auth/application"
	"moeserver/shared/domain"
	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/totp"

	"github.com/gin-gonic/gin"
)

// TOTPRoutes TOTP路由配置
type TOTPRoutes struct {
	handler           *TOTPHandler
	securityHandler   *TOTPSecurityHandler
	monitoringHandler *TOTPMonitoringHandler
	authMiddleware    *AuthMiddleware
	permissionHelper  *RBACPermissionHelper
}

// NewTOTPRoutes 创建TOTP路由
func NewTOTPRoutes(
	totpAuthService *application.TOTPAuthService,
	totpService totp.TOTPService,
	logger logging.Logger,
	authMiddleware *AuthMiddleware,
	permissionHelper *RBACPermissionHelper,
) *TOTPRoutes {
	return &TOTPRoutes{
		handler:           NewTOTPHandler(totpAuthService),
		securityHandler:   NewTOTPSecurityHandler(totpAuthService, permissionHelper),
		monitoringHandler: NewTOTPMonitoringHandler(totpService, logger),
		authMiddleware:    authMiddleware,
		permissionHelper:  permissionHelper,
	}
}

// RegisterRoutes 注册TOTP相关路由
// @title TOTP API
// @version 1.0
// @description TOTP双因子认证API接口
// @BasePath /api/v1
func (r *TOTPRoutes) RegisterRoutes(router *gin.RouterGroup) {
	// API版本控制
	v1 := router.Group("/v1")

	// 公开路由（不需要认证）- 用于登录过程中的双因子认证
	public := v1.Group("/auth/totp")
	{
		// 双因子认证验证（登录过程中使用）
		public.POST("/validate", r.handler.ValidateTOTPCode)
	}

	// 需要认证的路由 - 用于TOTP管理
	protected := v1.Group("/auth/totp")
	protected.Use(r.authMiddleware.RequireAuth()) // 确保用户已登录
	{
		// TOTP设置和管理
		protected.POST("/setup", r.handler.SetupTOTP)
		protected.POST("/verify-setup", r.handler.VerifyTOTPSetup)
		protected.POST("/disable", r.handler.DisableTOTP)
		protected.GET("/status", r.handler.GetTOTPStatus)
		protected.GET("/qrcode", r.handler.GetTOTPQRCode)

		// 恢复代码管理
		protected.POST("/recovery-codes/generate", r.handler.GenerateRecoveryCodes)
		protected.GET("/recovery-codes/status", r.handler.GetRecoveryCodesStatus)

		// TOTP策略信息
		protected.GET("/policy", r.handler.GetUserTOTPPolicy)
	}
}

// RegisterPublicRoutes 注册公开的TOTP路由（不需要认证）
// 这些路由主要用于登录过程中的双因子认证
func (r *TOTPRoutes) RegisterPublicRoutes(router *gin.RouterGroup) {
	// API版本控制
	v1 := router.Group("/v1")

	// 公开的双因子认证路由
	public := v1.Group("/auth/totp")
	{
		// 双因子认证验证（登录过程中使用）
		public.POST("/validate", r.handler.ValidateTOTPCode)
	}
}

// RegisterProtectedRoutes 注册需要认证的TOTP路由
// 这些路由用于已登录用户管理自己的TOTP设置
func (r *TOTPRoutes) RegisterProtectedRoutes(router *gin.RouterGroup) {
	// API版本控制
	v1 := router.Group("/v1")

	// 需要认证的TOTP管理路由
	protected := v1.Group("/auth/totp")
	protected.Use(r.authMiddleware.RequireAuth()) // 确保用户已登录
	{
		// TOTP设置和管理
		protected.POST("/setup", r.handler.SetupTOTP)
		protected.POST("/verify-setup", r.handler.VerifyTOTPSetup)
		protected.POST("/disable", r.handler.DisableTOTP)
		protected.GET("/status", r.handler.GetTOTPStatus)
		protected.GET("/qrcode", r.handler.GetTOTPQRCode)

		// 恢复代码管理
		protected.POST("/recovery-codes/generate", r.handler.GenerateRecoveryCodes)
		protected.GET("/recovery-codes/status", r.handler.GetRecoveryCodesStatus)

		// TOTP策略信息
		protected.GET("/policy", r.handler.GetUserTOTPPolicy)
	}
}

// RegisterAdminRoutes 注册管理员TOTP路由（如果需要）
// 这些路由用于管理员管理其他用户的TOTP设置
func (r *TOTPRoutes) RegisterAdminRoutes(router *gin.RouterGroup) {
	// API版本控制
	v1 := router.Group("/v1")

	// 管理员路由（需要管理员权限）
	admin := v1.Group("/admin/totp")
	admin.Use(r.authMiddleware.RequireAuth())                   // 确保用户已登录
	admin.Use(r.authMiddleware.RequireRoles("admin", "system")) // 确保用户有管理员权限
	{
		// 基础管理功能
		admin.GET("/users/:userID/status", r.handleGetUserTOTPStatusByAdmin)
		admin.POST("/users/:userID/force-disable", r.handleForceDisableUserTOTP)

		// 安全管理功能
		security := admin.Group("/security")
		{
			security.GET("/metrics", r.securityHandler.GetSecurityMetrics)
			security.GET("/lockout/:user_id", r.securityHandler.GetUserLockoutInfo)
			security.POST("/unlock/:user_id", r.securityHandler.UnlockUser)
			security.GET("/analyze/:user_id", r.securityHandler.AnalyzeUserBehavior)
			security.GET("/suspicious/:user_id", r.securityHandler.GetSuspiciousActivity)
			security.GET("/ip-analysis", r.securityHandler.GetIPBehaviorAnalysis)
		}

		// 监控功能
		monitoring := admin.Group("/monitoring")
		{
			monitoring.GET("/stats", r.monitoringHandler.GetRuntimeStats)
			monitoring.GET("/usage", r.monitoringHandler.GetUsageStats)
			monitoring.GET("/success-rate", r.monitoringHandler.GetSuccessRateMetrics)
			monitoring.GET("/security-report", r.monitoringHandler.GetSecurityReport)
			monitoring.GET("/metrics", r.monitoringHandler.GetMetrics)
			monitoring.POST("/reset-stats", r.monitoringHandler.ResetStats)
			monitoring.GET("/health", r.monitoringHandler.GetHealthStatus)
		}
	}
}

// handleGetUserTOTPStatusByAdmin 管理员获取指定用户的TOTP状态
func (r *TOTPRoutes) handleGetUserTOTPStatusByAdmin(c *gin.Context) {
	userID := c.Param("userID")
	if userID == "" {
		application.HandleAuthError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	// 构建请求
	request := &application.GetTOTPStatusRequest{
		UserID: userID,
	}

	// 调用应用服务
	response, err := r.handler.totpAuthService.GetTOTPStatus(c.Request.Context(), request)
	if err != nil {
		application.HandleAuthError(c, err)
		return
	}

	c.JSON(200, gin.H{
		"message": "获取用户TOTP状态成功",
		"data":    response,
	})
}

// handleForceDisableUserTOTP 管理员强制禁用指定用户的TOTP
func (r *TOTPRoutes) handleForceDisableUserTOTP(c *gin.Context) {
	userID := c.Param("userID")
	if userID == "" {
		application.HandleAuthError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	// 构建请求
	request := &application.DisableTOTPRequest{
		UserID: userID,
	}

	// 调用应用服务
	if err := r.handler.totpAuthService.DisableTOTP(c.Request.Context(), request); err != nil {
		application.HandleAuthError(c, err)
		return
	}

	c.JSON(200, gin.H{
		"message": "强制禁用用户TOTP成功",
	})
}
