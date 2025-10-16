package interfaces

import (
	"moeserver/internal/contexts/user/application"
	"moeserver/internal/contexts/user/application/dto"
	"moeserver/shared/domain"
	"moeserver/shared/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// UserHandler 用户HTTP处理器
type UserHandler struct {
	*BaseHandler
	userService application.UserApplicationService
}

// NewUserHandler 创建用户处理器
func NewUserHandler(
	logger logging.Logger,
	userService application.UserApplicationService,
) *UserHandler {
	return &UserHandler{
		BaseHandler: NewBaseHandler(logger),
		userService: userService,
	}
}

// CreateUser 创建用户
// @Summary 创建用户
// @Description 创建新用户
// @Tags Users
// @Accept json
// @Produce json
// @Param request body dto.CreateUserRequest true "创建用户请求"
// @Success 201 {object} APIResponse{data=dto.UserResponse} "用户创建成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 409 {object} APIResponse "用户已存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users [post]
func (h *UserHandler) CreateUser(c *gin.Context) {
	var request dto.CreateUserRequest

	// 绑定并验证请求参数
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	user, err := h.userService.CreateUser(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Created(c, user, "用户创建成功")
}

// GetUser 获取用户信息
// @Summary 获取用户信息
// @Description 根据用户ID获取用户详细信息
// @Tags Users
// @Produce json
// @Param id path string true "用户ID"
// @Success 200 {object} APIResponse{data=dto.UserResponse} "获取用户信息成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users/{id} [get]
func (h *UserHandler) GetUser(c *gin.Context) {
	userID := c.Param("id")
	if userID == "" {
		h.HandleError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	// 调用应用服务
	user, err := h.userService.GetUser(c.Request.Context(), userID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, user, "获取用户信息成功")
}

// GetUserByUsername 根据用户名获取用户信息
// @Summary 根据用户名获取用户信息
// @Description 根据用户名获取用户详细信息
// @Tags Users
// @Produce json
// @Param username path string true "用户名"
// @Success 200 {object} APIResponse{data=dto.UserResponse} "获取用户信息成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users/username/{username} [get]
func (h *UserHandler) GetUserByUsername(c *gin.Context) {
	username := c.Param("username")
	if username == "" {
		h.HandleError(c, domain.NewValidationError("用户名不能为空"))
		return
	}

	// 调用应用服务
	user, err := h.userService.GetUserByUsername(c.Request.Context(), username)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, user, "获取用户信息成功")
}

// UpdateUser 更新用户信息
// @Summary 更新用户信息
// @Description 更新用户基本信息
// @Tags Users
// @Accept json
// @Produce json
// @Param id path string true "用户ID"
// @Param request body dto.UpdateUserRequest true "更新用户请求"
// @Success 200 {object} APIResponse{data=dto.UserResponse} "用户更新成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 409 {object} APIResponse "邮箱已存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users/{id} [put]
func (h *UserHandler) UpdateUser(c *gin.Context) {
	userID := c.Param("id")
	if userID == "" {
		h.HandleError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	var request dto.UpdateUserRequest

	// 绑定并验证请求参数
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	user, err := h.userService.UpdateUser(c.Request.Context(), userID, &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, user, "用户更新成功")
}

// DeleteUser 删除用户
// @Summary 删除用户
// @Description 删除指定用户
// @Tags Users
// @Produce json
// @Param id path string true "用户ID"
// @Success 200 {object} APIResponse "用户删除成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users/{id} [delete]
func (h *UserHandler) DeleteUser(c *gin.Context) {
	userID := c.Param("id")
	if userID == "" {
		h.HandleError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	// 调用应用服务
	if err := h.userService.DeleteUser(c.Request.Context(), userID); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "用户删除成功")
}

// ListUsers 获取用户列表
// @Summary 获取用户列表
// @Description 分页获取用户列表
// @Tags Users
// @Produce json
// @Param page query int false "页码" default(1)
// @Param page_size query int false "每页数量" default(10)
// @Param username query string false "用户名筛选"
// @Param email query string false "邮箱筛选"
// @Param is_active query bool false "激活状态筛选"
// @Success 200 {object} APIResponse{data=dto.UserListResponse} "获取用户列表成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users [get]
func (h *UserHandler) ListUsers(c *gin.Context) {
	var request dto.UserQueryRequest

	// 绑定并验证查询参数
	if err := h.BindAndValidateQuery(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 设置默认值
	if request.Page <= 0 {
		request.Page = 1
	}
	if request.PageSize <= 0 {
		request.PageSize = 10
	}

	// 调用应用服务
	response, err := h.userService.ListUsers(c.Request.Context(), &request)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.PaginatedResponse(c, response)
}

// ChangePassword 修改密码
// @Summary 修改用户密码
// @Description 修改指定用户的密码
// @Tags Users
// @Accept json
// @Produce json
// @Param id path string true "用户ID"
// @Param request body dto.ChangePasswordRequest true "修改密码请求"
// @Success 200 {object} APIResponse "密码修改成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users/{id}/password [put]
func (h *UserHandler) ChangePassword(c *gin.Context) {
	userID := c.Param("id")
	if userID == "" {
		h.HandleError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	var request dto.ChangePasswordRequest

	// 绑定并验证请求参数
	if err := h.BindAndValidateJSON(c, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	// 调用应用服务
	if err := h.userService.ChangePassword(c.Request.Context(), userID, &request); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "密码修改成功")
}

// ActivateUser 激活用户
// @Summary 激活用户
// @Description 激活指定用户账户
// @Tags Users
// @Produce json
// @Param id path string true "用户ID"
// @Success 200 {object} APIResponse{data=dto.UserResponse} "用户激活成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users/{id}/activate [post]
func (h *UserHandler) ActivateUser(c *gin.Context) {
	userID := c.Param("id")
	if userID == "" {
		h.HandleError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	// 调用应用服务
	user, err := h.userService.ActivateUser(c.Request.Context(), userID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, user, "用户激活成功")
}

// DeactivateUser 停用用户
// @Summary 停用用户
// @Description 停用指定用户账户
// @Tags Users
// @Produce json
// @Param id path string true "用户ID"
// @Success 200 {object} APIResponse{data=dto.UserResponse} "用户停用成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users/{id}/deactivate [post]
func (h *UserHandler) DeactivateUser(c *gin.Context) {
	userID := c.Param("id")
	if userID == "" {
		h.HandleError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	// 调用应用服务
	user, err := h.userService.DeactivateUser(c.Request.Context(), userID)
	if err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, user, "用户停用成功")
}

// RecordUserLogin 记录用户登录
// @Summary 记录用户登录
// @Description 记录用户登录时间（内部使用）
// @Tags Users
// @Produce json
// @Param id path string true "用户ID"
// @Success 200 {object} APIResponse "登录记录成功"
// @Failure 400 {object} APIResponse "请求参数错误"
// @Failure 404 {object} APIResponse "用户不存在"
// @Failure 500 {object} APIResponse "内部服务器错误"
// @Router /api/v1/users/{id}/login [post]
func (h *UserHandler) RecordUserLogin(c *gin.Context) {
	userID := c.Param("id")
	if userID == "" {
		h.HandleError(c, domain.NewValidationError("用户ID不能为空"))
		return
	}

	// 调用应用服务
	if err := h.userService.RecordUserLogin(c.Request.Context(), userID); err != nil {
		h.HandleError(c, err)
		return
	}

	h.Success(c, nil, "登录记录成功")
}
