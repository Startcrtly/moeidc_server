package http

import (
	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// RBACRoutes RBAC路由配置
type RBACRoutes struct {
	roleHandler          *RoleHandler
	permissionHandler    *PermissionHandler
	userRoleHandler      *UserRoleHandler
	permissionMiddleware *PermissionMiddleware
}

// NewRBACRoutes 创建RBAC路由
func NewRBACRoutes(
	logger logging.Logger,
	roleService application.RoleService,
	permissionService application.PermissionService,
	userRoleService application.UserRoleService,
	permissionMiddleware *PermissionMiddleware,
	authorizationService application.AuthorizationService,
) *RBACRoutes {
	return &RBACRoutes{
		roleHandler:          NewRoleHandler(logger, roleService),
		permissionHandler:    NewPermissionHandler(logger, permissionService),
		userRoleHandler:      NewUserRoleHandler(logger, userRoleService, authorizationService),
		permissionMiddleware: permissionMiddleware,
	}
}

// RegisterRoutes 注册路由
func (r *RBACRoutes) RegisterRoutes(router *gin.RouterGroup) {
	// RBAC管理路由组
	rbac := router.Group("/rbac")

	// 角色管理路由
	roles := rbac.Group("/roles")
	{
		// 列出角色（需要查看角色权限）
		roles.GET("", r.permissionMiddleware.RequirePermission("rbac:role:read"), r.roleHandler.ListRoles)
		// 创建角色（需要创建角色权限）
		roles.POST("", r.permissionMiddleware.RequirePermission("rbac:role:create"), r.roleHandler.CreateRole)
		// 获取角色详情（需要查看角色权限）
		roles.GET("/:id", r.permissionMiddleware.RequirePermission("rbac:role:read"), r.roleHandler.GetRole)
		// 更新角色（需要更新角色权限）
		roles.PUT("/:id", r.permissionMiddleware.RequirePermission("rbac:role:update"), r.roleHandler.UpdateRole)
		// 删除角色（需要删除角色权限）
		roles.DELETE("/:id", r.permissionMiddleware.RequirePermission("rbac:role:delete"), r.roleHandler.DeleteRole)
		// 激活角色（需要更新角色权限）
		roles.POST("/:id/activate", r.permissionMiddleware.RequirePermission("rbac:role:update"), r.roleHandler.ActivateRole)
		// 停用角色（需要更新角色权限）
		roles.POST("/:id/deactivate", r.permissionMiddleware.RequirePermission("rbac:role:update"), r.roleHandler.DeactivateRole)
		// 分配权限给角色（需要管理角色权限）
		roles.POST("/:id/permissions", r.permissionMiddleware.RequirePermission("rbac:role:manage"), r.roleHandler.AssignPermissions)
		// 移除角色权限
		roles.DELETE("/:id/permissions", r.permissionMiddleware.RequirePermission("rbac:role:manage"), r.roleHandler.RemovePermissions)
		// 获取角色用户（需要查看角色权限）
		roles.GET("/:id/users", r.permissionMiddleware.RequirePermission("rbac:role:read"), r.userRoleHandler.GetRoleUsers)
	}

	// 权限管理路由
	permissions := rbac.Group("/permissions")
	{
		// 列出权限（需要查看权限权限）
		permissions.GET("", r.permissionMiddleware.RequirePermission("rbac:permission:read"), r.permissionHandler.ListPermissions)
		// 创建权限（需要创建权限权限）
		permissions.POST("", r.permissionMiddleware.RequirePermission("rbac:permission:create"), r.permissionHandler.CreatePermission)
		// 获取权限详情（需要查看权限权限）
		permissions.GET("/:id", r.permissionMiddleware.RequirePermission("rbac:permission:read"), r.permissionHandler.GetPermission)
		// 更新权限（需要更新权限权限）
		permissions.PUT("/:id", r.permissionMiddleware.RequirePermission("rbac:permission:update"), r.permissionHandler.UpdatePermission)
		// 删除权限（需要删除权限权限）
		permissions.DELETE("/:id", r.permissionMiddleware.RequirePermission("rbac:permission:delete"), r.permissionHandler.DeletePermission)
		// 按资源分组查询权限（需要查看权限权限）
		permissions.GET("/resource/:resource", r.permissionMiddleware.RequirePermission("rbac:permission:read"), r.permissionHandler.ListPermissionsByResource)
		// 根据代码获取权限（需要查看权限权限）
		permissions.GET("/code/:code", r.permissionMiddleware.RequirePermission("rbac:permission:read"), r.permissionHandler.GetPermissionByCode)
	}

	// 用户角色管理路由
	userRoles := rbac.Group("/user-roles")
	{
		// 分配角色给用户（需要分配角色权限）
		userRoles.POST("", r.permissionMiddleware.RequirePermission("rbac:user_role:assign"), r.userRoleHandler.AssignRole)
		// 从用户移除角色（需要移除角色权限）
		userRoles.DELETE("", r.permissionMiddleware.RequirePermission("rbac:user_role:remove"), r.userRoleHandler.RemoveRole)
		// 批量分配角色（需要分配角色权限）
		userRoles.POST("/batch", r.permissionMiddleware.RequirePermission("rbac:user_role:assign"), r.userRoleHandler.AssignRoles)
		// 批量移除角色（需要移除角色权限）
		userRoles.DELETE("/batch", r.permissionMiddleware.RequirePermission("rbac:user_role:remove"), r.userRoleHandler.RemoveRoles)
		// 延长角色过期时间（需要管理角色权限）
		userRoles.POST("/extend", r.permissionMiddleware.RequirePermission("rbac:user_role:manage"), r.userRoleHandler.ExtendRoleExpiration)
	}

	// 用户相关路由
	users := rbac.Group("/users")
	{
		// 获取用户所有角色（需要查看用户角色权限）
		users.GET("/:user_id/roles", r.permissionMiddleware.RequirePermission("rbac:user_role:read"), r.userRoleHandler.GetUserRoles)
		// 获取用户激活的角色（需要查看用户角色权限）
		users.GET("/:user_id/active-roles", r.permissionMiddleware.RequirePermission("rbac:user_role:read"), r.userRoleHandler.GetUserActiveRoles)
		// 获取用户权限列表（需要查看用户角色权限）
		users.GET("/:user_id/permissions", r.permissionMiddleware.RequirePermission("rbac:user_role:read"), r.userRoleHandler.GetUserPermissions)
	}
}