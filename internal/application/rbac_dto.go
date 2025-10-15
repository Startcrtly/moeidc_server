package application

import (
	"time"
	"moeserver/internal/domain"
)

// CreateRoleRequest 创建角色请求
// @Description 创建新角色的请求参数
type CreateRoleRequest struct {
	// Name 角色名称
	Name string `json:"name" example:"管理员"`
	// Description 角色描述
	Description string `json:"description,omitempty" example:"系统管理员角色，拥有所有权限"`
	// Permissions 权限ID列表
	Permissions []string `json:"permissions,omitempty" example:"[\"perm_001\",\"perm_002\"]"`
}

// Validate 验证创建角色请求
func (r *CreateRoleRequest) Validate() error {
	if r.Name == "" {
		return domain.NewValidationError("角色名称不能为空")
	}
	return nil
}

// UpdateRoleRequest 更新角色请求
// @Description 更新角色信息的请求参数
type UpdateRoleRequest struct {
	// ID 角色ID
	ID string `json:"id" swaggerignore:"true"`
	// Name 角色名称（可选）
	Name *string `json:"name,omitempty" example:"超级管理员"`
	// Description 角色描述（可选）
	Description *string `json:"description,omitempty" example:"超级管理员角色，拥有系统最高权限"`
	// IsActive 是否激活（可选）
	IsActive *bool `json:"is_active,omitempty" example:"true"`
}

// Validate 验证更新角色请求
func (r *UpdateRoleRequest) Validate() error {
	if r.ID == "" {
		return domain.NewValidationError("角色ID不能为空")
	}
	return nil
}

// ListRolesRequest 列出角色请求
// @Description 列出角色的查询参数
type ListRolesRequest struct {
	// ActiveOnly 只显示激活的角色
	ActiveOnly bool `json:"active_only" form:"active_only" example:"false"`
}

// Validate 验证列出角色请求
func (r *ListRolesRequest) Validate() error {
	return nil
}

// AssignPermissionsRequest 分配权限请求
// @Description 为角色分配权限的请求参数
type AssignPermissionsRequest struct {
	// RoleID 角色ID
	RoleID string `json:"role_id" swaggerignore:"true"`
	// PermissionIDs 权限ID列表
	PermissionIDs []string `json:"permission_ids" example:"[\"perm_001\",\"perm_002\"]"`
}

// Validate 验证分配权限请求
func (r *AssignPermissionsRequest) Validate() error {
	if r.RoleID == "" {
		return domain.NewValidationError("角色ID不能为空")
	}
	if len(r.PermissionIDs) == 0 {
		return domain.NewValidationError("权限ID列表不能为空")
	}
	return nil
}

// RemovePermissionsRequest 移除权限请求
// @Description 从角色移除权限的请求参数
type RemovePermissionsRequest struct {
	// RoleID 角色ID
	RoleID string `json:"role_id" swaggerignore:"true"`
	// PermissionIDs 权限ID列表
	PermissionIDs []string `json:"permission_ids" example:"[\"perm_001\",\"perm_002\"]"`
}

// Validate 验证移除权限请求
func (r *RemovePermissionsRequest) Validate() error {
	if r.RoleID == "" {
		return domain.NewValidationError("角色ID不能为空")
	}
	if len(r.PermissionIDs) == 0 {
		return domain.NewValidationError("权限ID列表不能为空")
	}
	return nil
}

// RoleResponse 角色响应
// @Description 角色信息的响应数据
type RoleResponse struct {
	// ID 角色唯一标识
	ID string `json:"id" example:"role_550e8400-e29b-41d4-a716-446655440000"`
	// Name 角色名称
	Name string `json:"name" example:"管理员"`
	// Description 角色描述
	Description string `json:"description" example:"系统管理员角色，拥有所有权限"`
	// IsActive 角色是否激活
	IsActive bool `json:"is_active" example:"true"`
	// Permissions 关联的权限列表
	Permissions []*PermissionResponse `json:"permissions"`
	// CreatedAt 创建时间
	CreatedAt time.Time `json:"created_at" example:"2023-01-01T00:00:00Z"`
	// UpdatedAt 更新时间
	UpdatedAt time.Time `json:"updated_at" example:"2023-01-01T00:00:00Z"`
}

// ListRolesResponse 列出角色响应
// @Description 角色列表的响应数据
type ListRolesResponse struct {
	// Roles 角色列表
	Roles []*RoleResponse `json:"roles"`
	// Total 总数
	Total int `json:"total" example:"10"`
}

// CreatePermissionRequest 创建权限请求
// @Description 创建新权限的请求参数
type CreatePermissionRequest struct {
	// Code 权限代码（唯一标识）
	Code string `json:"code" example:"rbac:role:create"`
	// Name 权限名称
	Name string `json:"name" example:"创建角色"`
	// Resource 资源类型
	Resource string `json:"resource" example:"Role"`
	// Action 操作类型
	Action string `json:"action" example:"create"`
	// Description 权限描述
	Description string `json:"description,omitempty" example:"允许创建角色"`
}

// Validate 验证创建权限请求
func (r *CreatePermissionRequest) Validate() error {
	if r.Code == "" {
		return domain.NewValidationError("权限代码不能为空")
	}
	if r.Name == "" {
		return domain.NewValidationError("权限名称不能为空")
	}
	if r.Resource == "" {
		return domain.NewValidationError("资源类型不能为空")
	}
	if r.Action == "" {
		return domain.NewValidationError("操作类型不能为空")
	}
	return nil
}

// UpdatePermissionRequest 更新权限请求
// @Description 更新权限信息的请求参数
type UpdatePermissionRequest struct {
	// ID 权限ID
	ID string `json:"id" swaggerignore:"true"`
	// Name 权限名称（可选）
	Name *string `json:"name,omitempty" example:"更新角色"`
	// Description 权限描述（可选）
	Description *string `json:"description,omitempty" example:"允许更新角色信息"`
}

// Validate 验证更新权限请求
func (r *UpdatePermissionRequest) Validate() error {
	if r.ID == "" {
		return domain.NewValidationError("权限ID不能为空")
	}
	return nil
}

// ListPermissionsRequest 列出权限请求
// @Description 列出权限的查询参数
type ListPermissionsRequest struct {
	// Resource 资源类型（可选）
	Resource string `json:"resource,omitempty" form:"resource" example:"Role"`
	// Action 操作类型（可选）
	Action string `json:"action,omitempty" form:"action" example:"create"`
}

// Validate 验证列出权限请求
func (r *ListPermissionsRequest) Validate() error {
	return nil
}

// PermissionResponse 权限响应
// @Description 权限信息的响应数据
type PermissionResponse struct {
	// ID 权限唯一标识
	ID string `json:"id" example:"perm_550e8400-e29b-41d4-a716-446655440000"`
	// Code 权限代码
	Code string `json:"code" example:"rbac:role:create"`
	// Name 权限名称
	Name string `json:"name" example:"创建角色"`
	// Resource 资源类型
	Resource string `json:"resource" example:"Role"`
	// Action 操作类型
	Action string `json:"action" example:"create"`
	// Description 权限描述
	Description string `json:"description" example:"允许创建角色"`
	// CreatedAt 创建时间
	CreatedAt time.Time `json:"created_at" example:"2023-01-01T00:00:00Z"`
}

// ListPermissionsResponse 列出权限响应
// @Description 权限列表的响应数据
type ListPermissionsResponse struct {
	// Permissions 权限列表
	Permissions []*PermissionResponse `json:"permissions"`
	// Total 总数
	Total int `json:"total" example:"10"`
}

// AssignRoleRequest 分配角色请求
// @Description 为用户分配角色的请求参数
type AssignRoleRequest struct {
	// UserID 用户ID
	UserID string `json:"user_id" example:"user_550e8400-e29b-41d4-a716-446655440000"`
	// RoleID 角色ID
	RoleID string `json:"role_id" example:"role_550e8400-e29b-41d4-a716-446655440000"`
	// AssignedBy 分配人
	AssignedBy string `json:"assigned_by" example:"admin_user_id"`
	// ExpiresAt 过期时间（可选）
	ExpiresAt *time.Time `json:"expires_at,omitempty" example:"2023-12-31T23:59:59Z"`
}

// Validate 验证分配角色请求
func (r *AssignRoleRequest) Validate() error {
	if r.UserID == "" {
		return domain.NewValidationError("用户ID不能为空")
	}
	if r.RoleID == "" {
		return domain.NewValidationError("角色ID不能为空")
	}
	if r.AssignedBy == "" {
		return domain.NewValidationError("分配人不能为空")
	}
	return nil
}

// RemoveRoleRequest 移除角色请求
// @Description 从用户移除角色的请求参数
type RemoveRoleRequest struct {
	// UserID 用户ID
	UserID string `json:"user_id" example:"user_550e8400-e29b-41d4-a716-446655440000"`
	// RoleID 角色ID
	RoleID string `json:"role_id" example:"role_550e8400-e29b-41d4-a716-446655440000"`
	// RemovedBy 移除人
	RemovedBy string `json:"removed_by" example:"admin_user_id"`
}

// Validate 验证移除角色请求
func (r *RemoveRoleRequest) Validate() error {
	if r.UserID == "" {
		return domain.NewValidationError("用户ID不能为空")
	}
	if r.RoleID == "" {
		return domain.NewValidationError("角色ID不能为空")
	}
	if r.RemovedBy == "" {
		return domain.NewValidationError("移除人不能为空")
	}
	return nil
}

// AssignRolesRequest 批量分配角色请求
// @Description 为用户批量分配角色的请求参数
type AssignRolesRequest struct {
	// UserID 用户ID
	UserID string `json:"user_id" example:"user_550e8400-e29b-41d4-a716-446655440000"`
	// RoleIDs 角色ID列表
	RoleIDs []string `json:"role_ids" example:"[\"role_001\",\"role_002\"]"`
	// AssignedBy 分配人
	AssignedBy string `json:"assigned_by" example:"admin_user_id"`
	// ExpiresAt 过期时间（可选）
	ExpiresAt *time.Time `json:"expires_at,omitempty" example:"2023-12-31T23:59:59Z"`
}

// Validate 验证批量分配角色请求
func (r *AssignRolesRequest) Validate() error {
	if r.UserID == "" {
		return domain.NewValidationError("用户ID不能为空")
	}
	if len(r.RoleIDs) == 0 {
		return domain.NewValidationError("角色ID列表不能为空")
	}
	if r.AssignedBy == "" {
		return domain.NewValidationError("分配人不能为空")
	}
	return nil
}

// RemoveRolesRequest 批量移除角色请求
// @Description 从用户批量移除角色的请求参数
type RemoveRolesRequest struct {
	// UserID 用户ID
	UserID string `json:"user_id" example:"user_550e8400-e29b-41d4-a716-446655440000"`
	// RoleIDs 角色ID列表
	RoleIDs []string `json:"role_ids" example:"[\"role_001\",\"role_002\"]"`
	// RemovedBy 移除人
	RemovedBy string `json:"removed_by" example:"admin_user_id"`
}

// Validate 验证批量移除角色请求
func (r *RemoveRolesRequest) Validate() error {
	if r.UserID == "" {
		return domain.NewValidationError("用户ID不能为空")
	}
	if len(r.RoleIDs) == 0 {
		return domain.NewValidationError("角色ID列表不能为空")
	}
	if r.RemovedBy == "" {
		return domain.NewValidationError("移除人不能为空")
	}
	return nil
}

// ExtendRoleExpirationRequest 延长角色过期时间请求
// @Description 延长用户角色过期时间的请求参数
type ExtendRoleExpirationRequest struct {
	// UserRoleID 用户角色ID
	UserRoleID string `json:"user_role_id" example:"user_role_550e8400-e29b-41d4-a716-446655440000"`
	// NewExpiresAt 新的过期时间
	NewExpiresAt *time.Time `json:"new_expires_at" example:"2024-12-31T23:59:59Z"`
}

// Validate 验证延长角色过期时间请求
func (r *ExtendRoleExpirationRequest) Validate() error {
	if r.UserRoleID == "" {
		return domain.NewValidationError("用户角色ID不能为空")
	}
	if r.NewExpiresAt == nil {
		return domain.NewValidationError("新的过期时间不能为空")
	}
	return nil
}

// UserRoleAssignment 用户角色分配
// @Description 用户角色分配信息
type UserRoleAssignment struct {
	// UserRoleID 用户角色ID
	UserRoleID string `json:"user_role_id" example:"user_role_550e8400-e29b-41d4-a716-446655440000"`
	// UserID 用户ID
	UserID string `json:"user_id" example:"user_550e8400-e29b-41d4-a716-446655440000"`
	// RoleID 角色ID
	RoleID string `json:"role_id" example:"role_550e8400-e29b-41d4-a716-446655440000"`
	// RoleName 角色名称
	RoleName string `json:"role_name" example:"管理员"`
	// AssignedBy 分配人
	AssignedBy string `json:"assigned_by" example:"admin_user_id"`
	// AssignedAt 分配时间
	AssignedAt time.Time `json:"assigned_at" example:"2023-01-01T00:00:00Z"`
	// ExpiresAt 过期时间（可选）
	ExpiresAt *time.Time `json:"expires_at,omitempty" example:"2023-12-31T23:59:59Z"`
	// IsActive 是否激活
	IsActive bool `json:"is_active" example:"true"`
	// IsExpired 是否已过期
	IsExpired bool `json:"is_expired" example:"false"`
	// IsTemporary 是否为临时角色
	IsTemporary bool `json:"is_temporary" example:"false"`
}

// UserRolesResponse 用户角色响应
// @Description 用户角色列表的响应数据
type UserRolesResponse struct {
	// UserID 用户ID
	UserID string `json:"user_id" example:"user_550e8400-e29b-41d4-a716-446655440000"`
	// RoleAssignments 角色分配列表
	RoleAssignments []*UserRoleAssignment `json:"role_assignments"`
	// Total 总数
	Total int `json:"total" example:"2"`
}

// RoleUsersResponse 角色用户响应
// @Description 角色用户列表的响应数据
type RoleUsersResponse struct {
	// RoleID 角色ID
	RoleID string `json:"role_id" example:"role_550e8400-e29b-41d4-a716-446655440000"`
	// RoleName 角色名称
	RoleName string `json:"role_name" example:"管理员"`
	// UserAssignments 用户分配列表
	UserAssignments []*UserRoleAssignment `json:"user_assignments"`
	// Total 总数
	Total int `json:"total" example:"5"`
}

// PermissionRequirement 权限要求
// @Description 权限要求信息
type PermissionRequirement struct {
	// Resource 资源类型
	Resource string `json:"resource" example:"Role"`
	// Action 操作类型
	Action string `json:"action" example:"create"`
	// Required 是否必需
	Required bool `json:"required" example:"true"`
}

// UserPermissionSummary 用户权限摘要
// @Description 用户权限摘要信息
type UserPermissionSummary struct {
	// UserID 用户ID
	UserID string `json:"user_id" example:"user_550e8400-e29b-41d4-a716-446655440000"`
	// TotalRoles 总角色数
	TotalRoles int `json:"total_roles" example:"3"`
	// ActiveRoles 激活角色数
	ActiveRoles int `json:"active_roles" example:"2"`
	// ExpiredRoles 过期角色数
	ExpiredRoles int `json:"expired_roles" example:"1"`
	// TotalPermissions 总权限数
	TotalPermissions int `json:"total_permissions" example:"15"`
	// DirectPermissions 直接权限数
	DirectPermissions int `json:"direct_permissions" example:"5"`
	// InheritedPermissions 继承权限数
	InheritedPermissions int `json:"inherited_permissions" example:"10"`
	// PermissionsByResource 按资源分组的权限数
	PermissionsByResource map[string]int `json:"permissions_by_resource" example:"{\"Role\":5,\"Permission\":3,\"User\":7}"`
	// LastUpdated 最后更新时间
	LastUpdated time.Time `json:"last_updated" example:"2023-01-01T00:00:00Z"`
}