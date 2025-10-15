package domain

import (
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// RoleID 角色ID值对象
type RoleID struct {
	value string
}

// NewRoleID 创建新的角色ID
func NewRoleID() *RoleID {
	return &RoleID{
		value: uuid.New().String(),
	}
}

// NewRoleIDFromString 从字符串创建角色ID
func NewRoleIDFromString(id string) (*RoleID, error) {
	if id == "" {
		return nil, NewValidationError("role ID cannot be empty")
	}

	// 验证UUID格式
	if _, err := uuid.Parse(id); err != nil {
		return nil, NewValidationError("invalid role ID format")
	}

	return &RoleID{value: id}, nil
}

// Value 获取角色ID值
func (r *RoleID) Value() string {
	return r.value
}

// String 实现Stringer接口
func (r *RoleID) String() string {
	return r.value
}

// Equals 比较两个角色ID是否相等
func (r *RoleID) Equals(other *RoleID) bool {
	if other == nil {
		return false
	}
	return r.value == other.value
}

// PermissionID 权限ID值对象
type PermissionID struct {
	value string
}

// NewPermissionID 创建新的权限ID
func NewPermissionID() *PermissionID {
	return &PermissionID{
		value: uuid.New().String(),
	}
}

// NewPermissionIDFromString 从字符串创建权限ID
func NewPermissionIDFromString(id string) (*PermissionID, error) {
	if id == "" {
		return nil, NewValidationError("permission ID cannot be empty")
	}

	// 验证UUID格式
	if _, err := uuid.Parse(id); err != nil {
		return nil, NewValidationError("invalid permission ID format")
	}

	return &PermissionID{value: id}, nil
}

// Value 获取权限ID值
func (p *PermissionID) Value() string {
	return p.value
}

// String 实现Stringer接口
func (p *PermissionID) String() string {
	return p.value
}

// Equals 比较两个权限ID是否相等
func (p *PermissionID) Equals(other *PermissionID) bool {
	if other == nil {
		return false
	}
	return p.value == other.value
}

// PermissionCode 权限代码值对象
type PermissionCode struct {
	value string
}

// permissionCodeRegex 权限代码正则表达式 (支持多级格式，如 user:create, rbac:role:create)
var permissionCodeRegex = regexp.MustCompile(`^[a-z][a-z0-9_]*(?::[a-z][a-z0-9_]*)+$`)

// NewPermissionCode 创建新的权限代码
func NewPermissionCode(code string) (*PermissionCode, error) {
	if code == "" {
		return nil, NewValidationError("permission code cannot be empty")
	}

	// 转换为小写并去除空格
	code = strings.ToLower(strings.TrimSpace(code))

	// 验证权限代码格式
	if !permissionCodeRegex.MatchString(code) {
		return nil, NewValidationError("invalid permission code format, expected format: resource:action or namespace:resource:action")
	}

	return &PermissionCode{value: code}, nil
}

// Value 获取权限代码值
func (p *PermissionCode) Value() string {
	return p.value
}

// String 实现Stringer接口
func (p *PermissionCode) String() string {
	return p.value
}

// Equals 比较两个权限代码是否相等
func (p *PermissionCode) Equals(other *PermissionCode) bool {
	if other == nil {
		return false
	}
	return p.value == other.value
}

// Resource 获取权限代码中的资源部分
func (p *PermissionCode) Resource() string {
	parts := strings.Split(p.value, ":")
	if len(parts) < 2 {
		return ""
	}
	// 对于多级格式如 rbac:role:create，资源部分是除最后一个之外的所有部分
	if len(parts) > 2 {
		return strings.Join(parts[:len(parts)-1], ":")
	}
	return parts[0]
}

// Action 获取权限代码中的操作部分
func (p *PermissionCode) Action() string {
	parts := strings.Split(p.value, ":")
	if len(parts) < 2 {
		return ""
	}
	// 操作部分总是最后一个部分
	return parts[len(parts)-1]
}

// UserRoleID 用户角色ID值对象
type UserRoleID struct {
	value string
}

// NewUserRoleID 创建新的用户角色ID
func NewUserRoleID() *UserRoleID {
	return &UserRoleID{
		value: uuid.New().String(),
	}
}

// NewUserRoleIDFromString 从字符串创建用户角色ID
func NewUserRoleIDFromString(id string) (*UserRoleID, error) {
	if id == "" {
		return nil, NewValidationError("user role ID cannot be empty")
	}

	// 验证UUID格式
	if _, err := uuid.Parse(id); err != nil {
		return nil, NewValidationError("invalid user role ID format")
	}

	return &UserRoleID{value: id}, nil
}

// Value 获取用户角色ID值
func (u *UserRoleID) Value() string {
	return u.value
}

// String 实现Stringer接口
func (u *UserRoleID) String() string {
	return u.value
}

// Equals 比较两个用户角色ID是否相等
func (u *UserRoleID) Equals(other *UserRoleID) bool {
	if other == nil {
		return false
	}
	return u.value == other.value
}

// UserID 用户ID值对象（用于RBAC系统）
type UserID struct {
	value string
}

// NewUserIDFromString 从字符串创建用户ID
func NewUserIDFromString(id string) (*UserID, error) {
	if id == "" {
		return nil, NewValidationError("user ID cannot be empty")
	}

	// 验证UUID格式
	if _, err := uuid.Parse(id); err != nil {
		return nil, NewValidationError("invalid user ID format")
	}

	return &UserID{value: id}, nil
}

// Value 获取用户ID值
func (u *UserID) Value() string {
	return u.value
}

// String 实现Stringer接口
func (u *UserID) String() string {
	return u.value
}

// Equals 比较两个用户ID是否相等
func (u *UserID) Equals(other *UserID) bool {
	if other == nil {
		return false
	}
	return u.value == other.value
}