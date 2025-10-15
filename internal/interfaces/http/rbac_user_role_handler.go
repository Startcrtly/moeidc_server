package http

import (
	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// UserRoleHandler 用户角色管理处理器
type UserRoleHandler struct {
	*BaseHandler
	userRoleService     application.UserRoleService
	authorizationService application.AuthorizationService
}

// NewUserRoleHandler 创建用户角色管理处理器
func NewUserRoleHandler(logger logging.Logger, userRoleService application.UserRoleService, authorizationService application.AuthorizationService) *UserRoleHandler {
	return &UserRoleHandler{
		BaseHandler:          NewBaseHandler(logger),
		userRoleService:      userRoleService,
		authorizationService: authorizationService,
	}
}

// AssignRole 分配角色给用户
// @Summary 分配角色给用户
// @Description 为指定用户分配角色，需要 rbac:user_role:assign 权限
// @Tags UserRole
// @Accept json
// @Produce json
// @Param request body application.AssignRoleRequest true "分配角色请求参数"
// @Success 200 {object} APIResponse{data=object{message=string}} "角色分配成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "用户或角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/user-roles [post]
func (h *UserRoleHandler) AssignRole(c *gin.Context) {
	var req application.AssignRoleRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	if err := h.userRoleService.AssignRole(c.Request.Context(), &req); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "角色分配成功"}, "角色分配成功")
}

// RemoveRole 从用户移除角色
// @Summary 从用户移除角色
// @Description 从指定用户移除角色，需要 rbac:user_role:remove 权限
// @Tags UserRole
// @Accept json
// @Produce json
// @Param request body application.RemoveRoleRequest true "移除角色请求参数"
// @Success 200 {object} APIResponse{data=object{message=string}} "角色移除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "用户或角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/user-roles [delete]
func (h *UserRoleHandler) RemoveRole(c *gin.Context) {
	var req application.RemoveRoleRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	if err := h.userRoleService.RemoveRole(c.Request.Context(), &req); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "角色移除成功"}, "角色移除成功")
}

// GetUserRoles 获取用户角色
// @Summary 获取用户角色
// @Description 获取指定用户的所有角色，需要 rbac:user_role:read 权限
// @Tags UserRole
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} APIResponse{data=application.UserRolesResponse} "获取用户角色成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/users/{user_id}/roles [get]
func (h *UserRoleHandler) GetUserRoles(c *gin.Context) {
	userID := c.Param("user_id")

	userRoles, err := h.userRoleService.GetUserRoles(c.Request.Context(), userID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, userRoles, "获取用户角色成功")
}

// GetUserActiveRoles 获取用户激活的角色
// @Summary 获取用户激活的角色
// @Description 获取指定用户的所有激活角色，需要 rbac:user_role:read 权限
// @Tags UserRole
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} APIResponse{data=application.UserRolesResponse} "获取用户激活的角色成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/users/{user_id}/active-roles [get]
func (h *UserRoleHandler) GetUserActiveRoles(c *gin.Context) {
	userID := c.Param("user_id")

	userRoles, err := h.userRoleService.GetUserActiveRoles(c.Request.Context(), userID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, userRoles, "获取用户激活的角色成功")
}

// GetRoleUsers 获取角色用户
// @Summary 获取角色用户
// @Description 获取拥有指定角色的所有用户，需要 rbac:role:read 权限
// @Tags UserRole
// @Produce json
// @Param role_id path string true "角色ID"
// @Success 200 {object} APIResponse{data=application.RoleUsersResponse} "获取角色用户成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{role_id}/users [get]
func (h *UserRoleHandler) GetRoleUsers(c *gin.Context) {
	roleID := c.Param("id")

	roleUsers, err := h.userRoleService.GetRoleUsers(c.Request.Context(), roleID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, roleUsers, "获取角色用户成功")
}

// AssignRoles 批量分配角色给用户
// @Summary 批量分配角色给用户
// @Description 为指定用户批量分配多个角色，需要 rbac:user_role:assign 权限
// @Tags UserRole
// @Accept json
// @Produce json
// @Param request body application.AssignRolesRequest true "批量分配角色请求参数"
// @Success 200 {object} APIResponse{data=object{message=string}} "角色批量分配成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "用户或角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/user-roles/batch [post]
func (h *UserRoleHandler) AssignRoles(c *gin.Context) {
	var req application.AssignRolesRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	if err := h.userRoleService.AssignRoles(c.Request.Context(), &req); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "角色批量分配成功"}, "角色批量分配成功")
}

// RemoveRoles 批量从用户移除角色
// @Summary 批量从用户移除角色
// @Description 从指定用户批量移除多个角色，需要 rbac:user_role:remove 权限
// @Tags UserRole
// @Accept json
// @Produce json
// @Param request body application.RemoveRolesRequest true "批量移除角色请求参数"
// @Success 200 {object} APIResponse{data=object{message=string}} "角色批量移除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "用户或角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/user-roles/batch [delete]
func (h *UserRoleHandler) RemoveRoles(c *gin.Context) {
	var req application.RemoveRolesRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	if err := h.userRoleService.RemoveRoles(c.Request.Context(), &req); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "角色批量移除成功"}, "角色批量移除成功")
}

// ExtendRoleExpiration 延长角色过期时间
// @Summary 延长角色过期时间
// @Description 延长用户角色的过期时间，需要 rbac:user_role:manage 权限
// @Tags UserRole
// @Accept json
// @Produce json
// @Param request body application.ExtendRoleExpirationRequest true "延长角色过期时间请求参数"
// @Success 200 {object} APIResponse{data=object{message=string}} "角色过期时间延长成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "用户角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/user-roles/extend [post]
func (h *UserRoleHandler) ExtendRoleExpiration(c *gin.Context) {
	var req application.ExtendRoleExpirationRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	if err := h.userRoleService.ExtendRoleExpiration(c.Request.Context(), &req); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "角色过期时间延长成功"}, "角色过期时间延长成功")
}

// GetUserPermissions 获取用户权限列表
// @Summary 获取用户权限列表
// @Description 获取指定用户的所有权限列表，需要 rbac:user_role:read 权限
// @Tags UserRole
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} APIResponse{data=[]string} "获取用户权限列表成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/users/{user_id}/permissions [get]
func (h *UserRoleHandler) GetUserPermissions(c *gin.Context) {
	userID := c.Param("user_id")

	permissions, err := h.authorizationService.GetUserPermissions(c.Request.Context(), userID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, permissions, "获取用户权限列表成功")
}