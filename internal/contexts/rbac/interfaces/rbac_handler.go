// Package interfaces contains the rbac context interfaces layer
package interfaces

import (
	"moeserver/internal/contexts/rbac/application"
	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/errors"

	"github.com/gin-gonic/gin"
)

// RBACHandler RBAC权限管理HTTP处理层
type RBACHandler struct {
	*BaseHandler
	rbacService application.RBACApplicationService
}

// NewRBACHandler 创建RBAC处理层
func NewRBACHandler(
	logger infrastructure.Logger,
	rbacService application.RBACApplicationService,
) *RBACHandler {
	return &RBACHandler{
		BaseHandler: NewBaseHandler(logger),
		rbacService: rbacService,
	}
}

// ============================================================================
// 权限验证相关接口
// ============================================================================

// CheckPermission 检查用户权限
// @Summary 检查用户权限
// @Description 检查指定用户是否拥有特定权限
// @Tags RBAC
// @Accept json
// @Produce json
// @Param user_id path string true "用户ID"
// @Param permission query string true "权限代码"
// @Success 200 {object} APIResponse{data=map[string]bool} "权限检查结果"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/users/{user_id}/permissions/check [get]
func (h *RBACHandler) CheckPermission(c *gin.Context) {
	userID := c.Param("user_id")
	if userID == "" {
		h.HandleError(c, errors.NewValidationError("用户ID不能为空"))
		return
	}

	permission := c.Query("permission")
	if permission == "" {
		h.HandleError(c, errors.NewValidationError("权限代码不能为空"))
		return
	}

	// 调用应用服务
	hasPermission, err := h.rbacService.HasPermission(c.Request.Context(), userID, permission)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, map[string]any{
		"user_id":        userID,
		"permission":     permission,
		"has_permission": hasPermission,
	}, "权限检查完成")
}

// GetUserPermissions 获取用户权限列表
// @Summary 获取用户权限列表
// @Description 获取指定用户的所有权限
// @Tags RBAC
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} APIResponse{data=[]string} "用户权限列表"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/users/{user_id}/permissions [get]
func (h *RBACHandler) GetUserPermissions(c *gin.Context) {
	userID := c.Param("user_id")
	if userID == "" {
		h.HandleError(c, errors.NewValidationError("用户ID不能为空"))
		return
	}

	// 调用应用服务
	permissions, err := h.rbacService.GetUserPermissions(c.Request.Context(), userID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, map[string]any{
		"user_id":     userID,
		"permissions": permissions,
		"total":       len(permissions),
	}, "获取用户权限成功")
}

// ValidateAPIAccess 验证API访问权限
// @Summary 验证API访问权限
// @Description 验证用户是否有权限访问特定资源和操作
// @Tags RBAC
// @Accept json
// @Produce json
// @Param user_id path string true "用户ID"
// @Param resource query string true "资源类型"
// @Param action query string true "操作类型"
// @Success 200 {object} APIResponse{data=map[string]bool} "访问权限验证结果"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/users/{user_id}/access/validate [get]
func (h *RBACHandler) ValidateAPIAccess(c *gin.Context) {
	userID := c.Param("user_id")
	if userID == "" {
		h.HandleError(c, errors.NewValidationError("用户ID不能为空"))
		return
	}

	resource := c.Query("resource")
	if resource == "" {
		h.HandleError(c, errors.NewValidationError("资源类型不能为空"))
		return
	}

	action := c.Query("action")
	if action == "" {
		h.HandleError(c, errors.NewValidationError("操作类型不能为空"))
		return
	}

	// 调用应用服务
	err := h.rbacService.ValidateAPIAccess(c.Request.Context(), userID, resource, action)
	hasAccess := err == nil

	if err != nil && !errors.IsForbiddenError(err) {
		h.HandleError(c, err)
		return
	}

	h.Success(c, map[string]any{
		"user_id":    userID,
		"resource":   resource,
		"action":     action,
		"has_access": hasAccess,
	}, "API访问权限验证完成")
}

// ============================================================================
// 角色管理相关接口
// ============================================================================

// CreateRole 创建角色
// @Summary 创建角色
// @Description 创建新的角色
// @Tags RBAC
// @Accept json
// @Produce json
// @Param request body application.CreateRoleRequest true "创建角色请求"
// @Success 201 {object} APIResponse{data=application.RoleResponse} "角色创建成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 409 {object} APIResponse "角色名称已存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles [post]
func (h *RBACHandler) CreateRole(c *gin.Context) {
	var request application.CreateRoleRequest

	// 绑定并验证请求参数
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	role, err := h.rbacService.CreateRole(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Created(c, role, "角色创建成功")
}

// GetRole 获取角色信息
// @Summary 获取角色信息
// @Description 根据角色ID获取角色详细信息
// @Tags RBAC
// @Produce json
// @Param id path string true "角色ID"
// @Success 200 {object} APIResponse{data=application.RoleResponse} "获取角色信息成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id} [get]
func (h *RBACHandler) GetRole(c *gin.Context) {
	roleID := c.Param("id")
	if roleID == "" {
		h.HandleError(c, errors.NewValidationError("角色ID不能为空"))
		return
	}

	// 调用应用服务
	role, err := h.rbacService.GetRole(c.Request.Context(), roleID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, role, "获取角色信息成功")
}

// UpdateRole 更新角色信息
// @Summary 更新角色信息
// @Description 更新角色基本信息
// @Tags RBAC
// @Accept json
// @Produce json
// @Param id path string true "角色ID"
// @Param request body application.UpdateRoleRequest true "更新角色请求"
// @Success 200 {object} APIResponse{data=application.RoleResponse} "角色更新成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id} [put]
func (h *RBACHandler) UpdateRole(c *gin.Context) {
	roleID := c.Param("id")
	if roleID == "" {
		h.HandleError(c, errors.NewValidationError("角色ID不能为空"))
		return
	}

	var request application.UpdateRoleRequest

	// 绑定并验证请求参�?
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 设置角色ID
	request.ID = roleID

	// 调用应用服务
	role, err := h.rbacService.UpdateRole(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, role, "角色更新成功")
}

// DeleteRole 删除角色
// @Summary 删除角色
// @Description 删除指定角色
// @Tags RBAC
// @Produce json
// @Param id path string true "角色ID"
// @Success 200 {object} APIResponse "角色删除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id} [delete]
func (h *RBACHandler) DeleteRole(c *gin.Context) {
	roleID := c.Param("id")
	if roleID == "" {
		h.HandleError(c, errors.NewValidationError("角色ID不能为空"))
		return
	}

	// 调用应用服务
	if err := h.rbacService.DeleteRole(c.Request.Context(), roleID); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "角色删除成功")
}

// ListRoles 获取角色列表
// @Summary 获取角色列表
// @Description 获取角色列表，支持筛选激活角色
// @Tags RBAC
// @Produce json
// @Param active_only query bool false "只显示激活的角色" default(false)
// @Success 200 {object} APIResponse{data=application.ListRolesResponse} "获取角色列表成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles [get]
func (h *RBACHandler) ListRoles(c *gin.Context) {
	var request application.ListRolesRequest

	// 绑定并验证查询参数
	if err := h.BindAndValidateQuery(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	response, err := h.rbacService.ListRoles(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, response, "获取角色列表成功")
}

// ============================================================================
// 权限管理相关接口
// ============================================================================

// CreatePermission 创建权限
// @Summary 创建权限
// @Description 创建新的权限
// @Tags RBAC
// @Accept json
// @Produce json
// @Param request body application.CreatePermissionRequest true "创建权限请求"
// @Success 201 {object} APIResponse{data=application.PermissionResponse} "权限创建成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 409 {object} APIResponse "权限代码已存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions [post]
func (h *RBACHandler) CreatePermission(c *gin.Context) {
	var request application.CreatePermissionRequest

	// 绑定并验证请求参数
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	permission, err := h.rbacService.CreatePermission(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Created(c, permission, "权限创建成功")
}

// GetPermission 获取权限信息
// @Summary 获取权限信息
// @Description 根据权限ID获取权限详细信息
// @Tags RBAC
// @Produce json
// @Param id path string true "权限ID"
// @Success 200 {object} APIResponse{data=application.PermissionResponse} "获取权限信息成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions/{id} [get]
func (h *RBACHandler) GetPermission(c *gin.Context) {
	permissionID := c.Param("id")
	if permissionID == "" {
		h.HandleError(c, errors.NewValidationError("权限ID不能为空"))
		return
	}

	// 调用应用服务
	permission, err := h.rbacService.GetPermission(c.Request.Context(), permissionID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, permission, "获取权限信息成功")
}

// UpdatePermission 更新权限信息
// @Summary 更新权限信息
// @Description 更新权限基本信息
// @Tags RBAC
// @Accept json
// @Produce json
// @Param id path string true "权限ID"
// @Param request body application.UpdatePermissionRequest true "更新权限请求"
// @Success 200 {object} APIResponse{data=application.PermissionResponse} "权限更新成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions/{id} [put]
func (h *RBACHandler) UpdatePermission(c *gin.Context) {
	permissionID := c.Param("id")
	if permissionID == "" {
		h.HandleError(c, errors.NewValidationError("权限ID不能为空"))
		return
	}

	var request application.UpdatePermissionRequest

	// 绑定并验证请求参�?
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 设置权限ID
	request.ID = permissionID

	// 调用应用服务
	permission, err := h.rbacService.UpdatePermission(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, permission, "权限更新成功")
}

// DeletePermission 删除权限
// @Summary 删除权限
// @Description 删除指定权限
// @Tags RBAC
// @Produce json
// @Param id path string true "权限ID"
// @Success 200 {object} APIResponse "权限删除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions/{id} [delete]
func (h *RBACHandler) DeletePermission(c *gin.Context) {
	permissionID := c.Param("id")
	if permissionID == "" {
		h.HandleError(c, errors.NewValidationError("权限ID不能为空"))
		return
	}

	// 调用应用服务
	if err := h.rbacService.DeletePermission(c.Request.Context(), permissionID); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "权限删除成功")
}

// ListPermissions 获取权限列表
// @Summary 获取权限列表
// @Description 获取权限列表，支持按资源和操作筛选
// @Tags RBAC
// @Produce json
// @Param resource query string false "资源类型筛选"
// @Param action query string false "操作类型筛选"
// @Success 200 {object} APIResponse{data=application.ListPermissionsResponse} "获取权限列表成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions [get]
func (h *RBACHandler) ListPermissions(c *gin.Context) {
	var request application.ListPermissionsRequest

	// 绑定并验证查询参�?
	if err := h.BindAndValidateQuery(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	response, err := h.rbacService.ListPermissions(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, response, "获取权限列表成功")
}

// ============================================================================
// 用户角色管理相关接口
// ============================================================================

// AssignRole 分配角色给用户
// @Summary 分配角色给用户
// @Description 为用户分配指定角色
// @Tags RBAC
// @Accept json
// @Produce json
// @Param request body application.AssignRoleRequest true "分配角色请求"
// @Success 200 {object} APIResponse "角色分配成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户或角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/user-roles/assign [post]
func (h *RBACHandler) AssignRole(c *gin.Context) {
	var request application.AssignRoleRequest

	// 绑定并验证请求参�?
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	if err := h.rbacService.AssignRole(c.Request.Context(), &request); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "角色分配成功")
}

// RemoveRole 从用户移除角色
// @Summary 从用户移除角色
// @Description 从用户移除指定角色
// @Tags RBAC
// @Accept json
// @Produce json
// @Param request body application.RemoveRoleRequest true "移除角色请求"
// @Success 200 {object} APIResponse "角色移除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户或角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/user-roles/remove [post]
func (h *RBACHandler) RemoveRole(c *gin.Context) {
	var request application.RemoveRoleRequest

	// 绑定并验证请求参�?
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	if err := h.rbacService.RemoveRole(c.Request.Context(), &request); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "角色移除成功")
}

// GetUserRoles 获取用户角色
// @Summary 获取用户角色
// @Description 获取指定用户的所有角色分配信息
// @Tags RBAC
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} APIResponse{data=application.UserRolesResponse} "获取用户角色成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/users/{user_id}/roles [get]
func (h *RBACHandler) GetUserRoles(c *gin.Context) {
	userID := c.Param("user_id")
	if userID == "" {
		h.HandleError(c, errors.NewValidationError("用户ID不能为空"))
		return
	}

	// 调用应用服务
	response, err := h.rbacService.GetUserRoles(c.Request.Context(), userID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, response, "获取用户角色成功")
}

// GetRoleUsers 获取角色用户
// @Summary 获取角色用户
// @Description 获取指定角色的所有用户分配信息
// @Tags RBAC
// @Produce json
// @Param role_id path string true "角色ID"
// @Success 200 {object} APIResponse{data=application.RoleUsersResponse} "获取角色用户成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{role_id}/users [get]
func (h *RBACHandler) GetRoleUsers(c *gin.Context) {
	roleID := c.Param("role_id")
	if roleID == "" {
		h.HandleError(c, errors.NewValidationError("角色ID不能为空"))
		return
	}

	// 调用应用服务
	response, err := h.rbacService.GetRoleUsers(c.Request.Context(), roleID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, response, "获取角色用户成功")
}

// ============================================================================
// 缓存管理相关接口
// ============================================================================

// InvalidateUserPermissionCache 使用户权限缓存失效
// @Summary 使用户权限缓存失效
// @Description 清除指定用户的权限缓存，使下次请求时重新加载
// @Tags RBAC
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} APIResponse "缓存清除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/cache/users/{user_id}/permissions [delete]
func (h *RBACHandler) InvalidateUserPermissionCache(c *gin.Context) {
	userID := c.Param("user_id")
	if userID == "" {
		h.HandleError(c, errors.NewValidationError("用户ID不能为空"))
		return
	}

	// 调用应用服务
	if err := h.rbacService.InvalidateUserPermissionCache(c.Request.Context(), userID); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "用户权限缓存清除成功")
}

// InvalidateRolePermissionCache 使角色权限缓存失效
// @Summary 使角色权限缓存失效
// @Description 清除指定角色的权限缓存，使下次请求时重新加载
// @Tags RBAC
// @Produce json
// @Param role_id path string true "角色ID"
// @Success 200 {object} APIResponse "缓存清除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/cache/roles/{role_id}/permissions [delete]
func (h *RBACHandler) InvalidateRolePermissionCache(c *gin.Context) {
	roleID := c.Param("role_id")
	if roleID == "" {
		h.HandleError(c, errors.NewValidationError("角色ID不能为空"))
		return
	}

	// 调用应用服务
	if err := h.rbacService.InvalidateRolePermissionCache(c.Request.Context(), roleID); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "角色权限缓存清除成功")
}

// WarmupPermissionCache 预热权限缓存
// @Summary 预热权限缓存
// @Description 预热权限缓存以提高性能
// @Tags RBAC
// @Produce json
// @Success 200 {object} APIResponse "缓存预热成功"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/cache/warmup [post]
func (h *RBACHandler) WarmupPermissionCache(c *gin.Context) {
	// 调用应用服务
	if err := h.rbacService.WarmupPermissionCache(c.Request.Context()); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "权限缓存预热成功")
}

// GetCacheStats 获取缓存统计信息
// @Summary 获取缓存统计信息
// @Description 获取权限缓存的统计信息，包括用户数、角色数、权限数等
// @Tags RBAC
// @Produce json
// @Success 200 {object} APIResponse{data=application.CacheStatsResponse} "获取缓存统计成功"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/cache/stats [get]
func (h *RBACHandler) GetCacheStats(c *gin.Context) {
	// 调用应用服务
	stats, err := h.rbacService.GetCacheStats(c.Request.Context())
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, stats, "获取缓存统计成功")
}
