package dto

import "time"

// CreateUserRequest 创建用户请求
type CreateUserRequest struct {
	Username string `json:"username" validate:"required,min=3,max=20"`
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=6"`
}

// UpdateUserRequest 更新用户请求
type UpdateUserRequest struct {
	Email *string `json:"email,omitempty" validate:"omitempty,email"`
}

// ChangePasswordRequest 修改密码请求
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=6"`
}

// UserResponse 用户响应
type UserResponse struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	Email       string     `json:"email"`
	Roles       []string   `json:"roles"`
	IsActive    bool       `json:"is_active"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// UserListResponse 用户列表响应
type UserListResponse struct {
	Users      []UserResponse `json:"users"`
	Total      int64          `json:"total"`
	Page       int            `json:"page"`
	PageSize   int            `json:"page_size"`
	TotalPages int            `json:"total_pages"`
}

// UserQueryRequest 用户查询请求
type UserQueryRequest struct {
	Page     int    `json:"page" validate:"min=1"`
	PageSize int    `json:"page_size" validate:"min=1,max=100"`
	Username string `json:"username,omitempty"`
	Email    string `json:"email,omitempty"`
	IsActive *bool  `json:"is_active,omitempty"`
}

// ActivateUserRequest 激活用户请求
type ActivateUserRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// DeactivateUserRequest 停用用户请求
type DeactivateUserRequest struct {
	UserID string `json:"user_id" validate:"required"`
	Reason string `json:"reason,omitempty"`
}

// DeleteUserRequest 删除用户请求
type DeleteUserRequest struct {
	UserID string `json:"user_id" validate:"required"`
	Reason string `json:"reason,omitempty"`
}

// UserRoleRequest 用户角色请求
type UserRoleRequest struct {
	UserID string `json:"user_id" validate:"required"`
	Role   string `json:"role" validate:"required"`
}

// UserLoginRequest 用户登录请求（用于记录登录）
type UserLoginRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// BatchUserOperationRequest 批量用户操作请求
type BatchUserOperationRequest struct {
	UserIDs   []string `json:"user_ids" validate:"required,min=1"`
	Operation string   `json:"operation" validate:"required,oneof=activate deactivate delete"`
	Reason    string   `json:"reason,omitempty"`
}

// BatchUserOperationResponse 批量用户操作响应
type BatchUserOperationResponse struct {
	SuccessCount int      `json:"success_count"`
	FailureCount int      `json:"failure_count"`
	Errors       []string `json:"errors,omitempty"`
}

// UserStatisticsResponse 用户统计响应
type UserStatisticsResponse struct {
	TotalUsers   int64 `json:"total_users"`
	ActiveUsers  int64 `json:"active_users"`
	InactiveUsers int64 `json:"inactive_users"`
	NewUsersToday int64 `json:"new_users_today"`
	NewUsersThisWeek int64 `json:"new_users_this_week"`
	NewUsersThisMonth int64 `json:"new_users_this_month"`
}