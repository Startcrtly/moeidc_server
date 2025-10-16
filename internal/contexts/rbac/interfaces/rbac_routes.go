package interfaces

import (
	"moeserver/internal/contexts/rbac/application"
	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// RBACRoutes RBAC路由
type RBACRoutes struct {
	logger               infrastructure.Logger
	rbacHandler          *RBACHandler
	permissionMiddleware *PermissionMiddleware
}

// NewRBACRoutes 创建RBAC路由
func NewRBACRoutes(
	logger infrastructure.Logger,
	rbacService application.RBACApplicationService,
) *RBACRoutes {
	return &RBACRoutes{
		logger:               logger,
		rbacHandler:          NewRBACHandler(logger, rbacService),
		permissionMiddleware: NewPermissionMiddleware(rbacService, logger),
	}
}

// RegisterRoutes 注册路由
func (r *RBACRoutes) RegisterRoutes(router *gin.RouterGroup) {
	// RBAC管理路由组
	rbac := router.Group("/rbac")
	{
		// 权限验证相关路由
		permissions := rbac.Group("/permissions")
		{
			// 权限管理 - 需要权限管理权限
			permissions.POST("",
				r.permissionMiddleware.RequirePermission("rbac:permission:create"),
				r.rbacHandler.CreatePermission)
			permissions.GET("",
				r.permissionMiddleware.RequirePermission("rbac:permission:read"),
				r.rbacHandler.ListPermissions)
			permissions.GET("/:id",
				r.permissionMiddleware.RequirePermission("rbac:permission:read"),
				r.rbacHandler.GetPermission)
			permissions.PUT("/:id",
				r.permissionMiddleware.RequirePermission("rbac:permission:update"),
				r.rbacHandler.UpdatePermission)
			permissions.DELETE("/:id",
				r.permissionMiddleware.RequirePermission("rbac:permission:delete"),
				r.rbacHandler.DeletePermission)
		}

		// 角色管理相关路由
		roles := rbac.Group("/roles")
		{
			// 角色管理 - 需要角色管理权限
			roles.POST("",
				r.permissionMiddleware.RequirePermission("rbac:role:create"),
				r.rbacHandler.CreateRole)
			roles.GET("",
				r.permissionMiddleware.RequirePermission("rbac:role:read"),
				r.rbacHandler.ListRoles)
			roles.GET("/:id",
				r.permissionMiddleware.RequirePermission("rbac:role:read"),
				r.rbacHandler.GetRole)
			roles.PUT("/:id",
				r.permissionMiddleware.RequirePermission("rbac:role:update"),
				r.rbacHandler.UpdateRole)
			roles.DELETE("/:id",
				r.permissionMiddleware.RequirePermission("rbac:role:delete"),
				r.rbacHandler.DeleteRole)

			// 角色用户管理
			roles.GET("/:role_id/users",
				r.permissionMiddleware.RequirePermission("rbac:role:read"),
				r.rbacHandler.GetRoleUsers)
		}

		// 用户权限相关路由
		users := rbac.Group("/users")
		{
			// 用户权限查询 - 需要用户权限查询权限
			users.GET("/:user_id/permissions",
				r.permissionMiddleware.RequireAnyPermission("rbac:user:read", "rbac:permission:read"),
				r.rbacHandler.GetUserPermissions)
			users.GET("/:user_id/permissions/check",
				r.permissionMiddleware.RequireAnyPermission("rbac:user:read", "rbac:permission:read"),
				r.rbacHandler.CheckPermission)
			users.GET("/:user_id/access/validate",
				r.permissionMiddleware.RequireAnyPermission("rbac:user:read", "rbac:permission:read"),
				r.rbacHandler.ValidateAPIAccess)

			// 用户角色管理
			users.GET("/:user_id/roles",
				r.permissionMiddleware.RequirePermission("rbac:user:read"),
				r.rbacHandler.GetUserRoles)
		}

		// 用户角色分配相关路由
		userRoles := rbac.Group("/user-roles")
		{
			// 角色分配和移除 - 需要用户角色管理权限
			userRoles.POST("/assign",
				r.permissionMiddleware.RequirePermission("rbac:user-role:assign"),
				r.rbacHandler.AssignRole)
			userRoles.POST("/remove",
				r.permissionMiddleware.RequirePermission("rbac:user-role:remove"),
				r.rbacHandler.RemoveRole)
		}

		// 缓存管理相关路由
		cache := rbac.Group("/cache")
		{
			// 缓存管理 - 需要系统管理权限
			cache.DELETE("/users/:user_id/permissions",
				r.permissionMiddleware.RequirePermission("rbac:cache:manage"),
				r.rbacHandler.InvalidateUserPermissionCache)
			cache.DELETE("/roles/:role_id/permissions",
				r.permissionMiddleware.RequirePermission("rbac:cache:manage"),
				r.rbacHandler.InvalidateRolePermissionCache)
			cache.POST("/warmup",
				r.permissionMiddleware.RequirePermission("rbac:cache:manage"),
				r.rbacHandler.WarmupPermissionCache)
			cache.GET("/stats",
				r.permissionMiddleware.RequirePermission("rbac:cache:read"),
				r.rbacHandler.GetCacheStats)
		}
	}

	r.logger.Info("RBAC routes registered successfully",
		logging.NewField("routes_count", r.countRoutes()),
		logging.NewField("base_path", "/rbac"))
}

// RegisterPublicRoutes 注册公共路由（不需要权限验证）
func (r *RBACRoutes) RegisterPublicRoutes(router *gin.RouterGroup) {
	// 公共RBAC路由组（如果有需要的话）
	publicRbac := router.Group("/rbac/public")
	{
		// 这里可以添加不需要权限验证的公共接口
		// 例如：获取权限列表用于前端显示等
		_ = publicRbac // 暂时没有公共接口
	}

	r.logger.Info("RBAC public routes registered successfully",
		logging.NewField("base_path", "/rbac/public"))
}

// GetPermissionMiddleware 获取权限中间件（供其他模块使用）
func (r *RBACRoutes) GetPermissionMiddleware() *PermissionMiddleware {
	return r.permissionMiddleware
}

// countRoutes 计算路由数量
func (r *RBACRoutes) countRoutes() int {
	// 权限管理: 5个路由
	// 角色管理: 6个路由
	// 用户权限: 4个路由
	// 用户角色分配: 2个路由
	// 缓存管理: 4个路由
	return 21
}
