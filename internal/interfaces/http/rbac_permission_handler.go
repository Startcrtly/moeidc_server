package http

import (
	"net/http"

	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// PermissionHandler 权限管理处理器
type PermissionHandler struct {
	*BaseHandler
	permissionService application.PermissionService
}

// NewPermissionHandler 创建权限管理处理器
func NewPermissionHandler(logger logging.Logger, permissionService application.PermissionService) *PermissionHandler {
	return &PermissionHandler{
		BaseHandler:       NewBaseHandler(logger),
		permissionService: permissionService,
	}
}

// CreatePermission 创建权限
// @Summary 创建权限
// @Description 创建新的权限，需要 rbac:permission:create 权限
// @Tags Permission
// @Accept json
// @Produce json
// @Param request body application.CreatePermissionRequest true "创建权限请求参数"
// @Success 201 {object} APIResponse{data=application.PermissionResponse} "创建权限成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions [post]
func (h *PermissionHandler) CreatePermission(c *gin.Context) {
	var req application.CreatePermissionRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	permission, err := h.permissionService.CreatePermission(c.Request.Context(), &req)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Created(c, permission, "权限创建成功")
}

// UpdatePermission 更新权限
// @Summary 更新权限
// @Description 更新权限信息，需要 rbac:permission:update 权限
// @Tags Permission
// @Accept json
// @Produce json
// @Param id path string true "权限ID"
// @Param request body application.UpdatePermissionRequest true "更新权限请求参数"
// @Success 200 {object} APIResponse{data=application.PermissionResponse} "更新权限成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions/{id} [put]
func (h *PermissionHandler) UpdatePermission(c *gin.Context) {
	var req application.UpdatePermissionRequest
	if err := h.BindAndValidateJSON(c, &req); err != nil {
		h.HandleError(c, err)
		return
	}

	req.ID = c.Param("id")

	permission, err := h.permissionService.UpdatePermission(c.Request.Context(), &req)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, permission, "权限更新成功")
}

// DeletePermission 删除权限
// @Summary 删除权限
// @Description 删除指定权限，需要 rbac:permission:delete 权限
// @Tags Permission
// @Produce json
// @Param id path string true "权限ID"
// @Success 204 "删除权限成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions/{id} [delete]
func (h *PermissionHandler) DeletePermission(c *gin.Context) {
	permissionID := c.Param("id")

	if err := h.permissionService.DeletePermission(c.Request.Context(), permissionID); err != nil {
		h.HandleError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// GetPermission 获取权限
// @Summary 获取权限详情
// @Description 获取指定权限的详细信息，需要 rbac:permission:read 权限
// @Tags Permission
// @Produce json
// @Param id path string true "权限ID"
// @Success 200 {object} APIResponse{data=application.PermissionResponse} "获取权限详情成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions/{id} [get]
func (h *PermissionHandler) GetPermission(c *gin.Context) {
	permissionID := c.Param("id")

	permission, err := h.permissionService.GetPermission(c.Request.Context(), permissionID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, permission, "获取权限详情成功")
}

// ListPermissions 列出权限
// @Summary 列出权限
// @Description 列出系统中的所有权限，需要 rbac:permission:read 权限
// @Tags Permission
// @Produce json
// @Param resource query string false "资源类型"
// @Param action query string false "操作类型"
// @Success 200 {object} APIResponse{data=application.ListPermissionsResponse} "获取权限列表成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions [get]
func (h *PermissionHandler) ListPermissions(c *gin.Context) {
	var req application.ListPermissionsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		h.HandleError(c, err)
		return
	}

	permissions, err := h.permissionService.ListPermissions(c.Request.Context(), &req)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, permissions, "获取权限列表成功")
}

// ListPermissionsByResource 按资源分组查询权限
// @Summary 按资源分组查询权限
// @Description 根据资源类型分组查询权限，需要 rbac:permission:read 权限
// @Tags Permission
// @Produce json
// @Param resource path string true "资源类型"
// @Success 200 {object} APIResponse{data=application.ListPermissionsResponse} "按资源分组查询权限成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions/resource/{resource} [get]
func (h *PermissionHandler) ListPermissionsByResource(c *gin.Context) {
	resource := c.Param("resource")

	permissions, err := h.permissionService.ListPermissionsByResource(c.Request.Context(), resource)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, permissions, "按资源分组查询权限成功")
}

// GetPermissionByCode 根据代码获取权限
// @Summary 根据代码获取权限
// @Description 根据权限代码获取权限信息，需要 rbac:permission:read 权限
// @Tags Permission
// @Produce json
// @Param code path string true "权限代码"
// @Success 200 {object} APIResponse{data=application.PermissionResponse} "根据代码获取权限成功"
// @Failure 401 {object} APIResponse "未授权"
// @Failure 403 {object} APIResponse "权限不足"
// @Failure 404 {object} APIResponse "权限不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/rbac/permissions/code/{code} [get]
func (h *PermissionHandler) GetPermissionByCode(c *gin.Context) {
	code := c.Param("code")

	permission, err := h.permissionService.GetPermissionByCode(c.Request.Context(), code)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, permission, "根据代码获取权限成功")
}