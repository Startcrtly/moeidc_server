package http

import (
	"net/http"

	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// RoleHandler 角色管理处理器
type RoleHandler struct {
	*BaseHandler
	roleService application.RoleService
}

// NewRoleHandler 创建角色管理处理器
func NewRoleHandler(logger logging.Logger, roleService application.RoleService) *RoleHandler {
	return &RoleHandler{
		BaseHandler: NewBaseHandler(logger),
		roleService: roleService,
	}
}

// CreateRole 创建角色
// @Summary 创建角色
// @Description 创建新的角色，需要 rbac:role:create 权限
// @Tags Role
// @Accept json
// @Produce json
// @Param request body application.CreateRoleRequest true "创建角色请求参数"
// @Success 201 {object} APIResponse{data=application.RoleResponse} "创建角色成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles [post]
func (h *RoleHandler) CreateRole(c *gin.Context) {
	var req application.CreateRoleRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	role, err := h.roleService.CreateRole(c.Request.Context(), &req)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Created(c, role, "角色创建成功")
}

// UpdateRole 更新角色
// @Summary 更新角色
// @Description 更新角色信息，需要 rbac:role:update 权限
// @Tags Role
// @Accept json
// @Produce json
// @Param id path string true "角色ID"
// @Param request body application.UpdateRoleRequest true "更新角色请求参数"
// @Success 200 {object} APIResponse{data=application.RoleResponse} "更新角色成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id} [put]
func (h *RoleHandler) UpdateRole(c *gin.Context) {
	var req application.UpdateRoleRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	req.ID = c.Param("id")

	role, err := h.roleService.UpdateRole(c.Request.Context(), &req)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, role, "角色更新成功")
}

// DeleteRole 删除角色
// @Summary 删除角色
// @Description 删除指定角色，需要 rbac:role:delete 权限
// @Tags Role
// @Produce json
// @Param id path string true "角色ID"
// @Success 204 "删除角色成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id} [delete]
func (h *RoleHandler) DeleteRole(c *gin.Context) {
	roleID := c.Param("id")

	if err := h.roleService.DeleteRole(c.Request.Context(), roleID); err != nil {
		h.HandleError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// GetRole 获取角色
// @Summary 获取角色详情
// @Description 获取指定角色的详细信息，需要 rbac:role:read 权限
// @Tags Role
// @Produce json
// @Param id path string true "角色ID"
// @Success 200 {object} APIResponse{data=application.RoleResponse} "获取角色详情成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id} [get]
func (h *RoleHandler) GetRole(c *gin.Context) {
	roleID := c.Param("id")

	role, err := h.roleService.GetRole(c.Request.Context(), roleID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, role, "获取角色详情成功")
}

// ListRoles 列出角色
// @Summary 列出角色
// @Description 列出系统中的所有角色，需要 rbac:role:read 权限
// @Tags Role
// @Produce json
// @Param active_only query bool false "只显示激活的角色"
// @Success 200 {object} APIResponse{data=application.ListRolesResponse} "获取角色列表成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles [get]
func (h *RoleHandler) ListRoles(c *gin.Context) {
	var req application.ListRolesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		h.HandleError(c, err)
		return
	}

	roles, err := h.roleService.ListRoles(c.Request.Context(), &req)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, roles, "获取角色列表成功")
}

// AssignPermissions 分配权限给角色
// @Summary 分配权限给角色
// @Description 为指定角色分配权限，需要 rbac:role:manage 权限
// @Tags Role
// @Accept json
// @Produce json
// @Param id path string true "角色ID"
// @Param request body application.AssignPermissionsRequest true "分配权限请求参数"
// @Success 200 {object} APIResponse{data=object{message=string}} "权限分配成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "角色或权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id}/permissions [post]
func (h *RoleHandler) AssignPermissions(c *gin.Context) {
	var req application.AssignPermissionsRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	req.RoleID = c.Param("id")

	if err := h.roleService.AssignPermissions(c.Request.Context(), &req); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "权限分配成功"}, "权限分配成功")
}

// RemovePermissions 从角色移除权限
// @Summary 从角色移除权限
// @Description 从指定角色移除权限，需要 rbac:role:manage 权限
// @Tags Role
// @Accept json
// @Produce json
// @Param id path string true "角色ID"
// @Param request body application.RemovePermissionsRequest true "移除权限请求参数"
// @Success 200 {object} APIResponse{data=object{message=string}} "权限移除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "角色或权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id}/permissions [delete]
func (h *RoleHandler) RemovePermissions(c *gin.Context) {
	var req application.RemovePermissionsRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	req.RoleID = c.Param("id")

	if err := h.roleService.RemovePermissions(c.Request.Context(), &req); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "权限移除成功"}, "权限移除成功")
}

// ActivateRole 激活角色
// @Summary 激活角色
// @Description 激活指定角色，使其可用，需要 rbac:role:update 权限
// @Tags Role
// @Produce json
// @Param id path string true "角色ID"
// @Success 200 {object} APIResponse{data=object{message=string}} "角色激活成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id}/activate [post]
func (h *RoleHandler) ActivateRole(c *gin.Context) {
	roleID := c.Param("id")

	if err := h.roleService.ActivateRole(c.Request.Context(), roleID); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "角色激活成功"}, "角色激活成功")
}

// DeactivateRole 停用角色
// @Summary 停用角色
// @Description 停用指定角色，使其不可用，需要 rbac:role:update 权限
// @Tags Role
// @Produce json
// @Param id path string true "角色ID"
// @Success 200 {object} APIResponse{data=object{message=string}} "角色停用成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "角色不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/roles/{id}/deactivate [post]
func (h *RoleHandler) DeactivateRole(c *gin.Context) {
	roleID := c.Param("id")

	if err := h.roleService.DeactivateRole(c.Request.Context(), roleID); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, gin.H{"message": "角色停用成功"}, "角色停用成功")
}