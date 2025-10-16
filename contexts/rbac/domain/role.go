package domain

import (
	"strings"
	"time"

	"moeserver/shared/domain"

	"github.com/google/uuid"
)

// Role 角色聚合根
type Role struct {
	*domain.BaseAggregateRoot
	id          *RoleID
	name        string
	description string
	permissions []*PermissionID
	isActive    bool
}

// NewRole 创建新角色
func NewRole(name, description string) (*Role, error) {
	if err := validateRoleName(name); err != nil {
		return nil, err
	}

	role := &Role{
		BaseAggregateRoot: domain.NewBaseAggregateRoot(),
		id:                NewRoleID(),
		name:              strings.TrimSpace(name),
		description:       strings.TrimSpace(description),
		permissions:       make([]*PermissionID, 0),
		isActive:          true,
	}

	// 添加角色创建事件
	role.AddDomainEvent(NewRoleCreatedEvent(role.id.Value(), role.name, role.description, ""))

	return role, nil
}

// NewRoleFromRepository 从仓储创建角色（用于重建聚合根）
func NewRoleFromRepository(id, name, description string, permissions []string, isActive bool, createdAt, updatedAt time.Time) (*Role, error) {
	roleID, err := NewRoleIDFromString(id)
	if err != nil {
		return nil, err
	}

	if err := validateRoleName(name); err != nil {
		return nil, err
	}

	// 转换权限ID列表
	permissionIDs := make([]*PermissionID, 0, len(permissions))
	for _, permID := range permissions {
		permissionID, err := NewPermissionIDFromString(permID)
		if err != nil {
			return nil, err
		}
		permissionIDs = append(permissionIDs, permissionID)
	}

	baseEntity := domain.NewBaseEntityWithID(id)
	baseEntity.SetCreatedAt(createdAt)
	baseEntity.SetUpdatedAt(updatedAt)

	role := &Role{
		BaseAggregateRoot: &domain.BaseAggregateRoot{
			BaseEntity: baseEntity,
		},
		id:          roleID,
		name:        name,
		description: description,
		permissions: permissionIDs,
		isActive:    isActive,
	}

	return role, nil
}

// RoleID 获取角色ID
func (r *Role) RoleID() *RoleID {
	return r.id
}

// Name 获取角色名称
func (r *Role) Name() string {
	return r.name
}

// Description 获取角色描述
func (r *Role) Description() string {
	return r.description
}

// Permissions 获取权限列表
func (r *Role) Permissions() []*PermissionID {
	// 返回副本以防止外部修改
	permissions := make([]*PermissionID, len(r.permissions))
	copy(permissions, r.permissions)
	return permissions
}

// IsActive 检查角色是否激活
func (r *Role) IsActive() bool {
	return r.isActive
}

// UpdateName 更新角色名称
func (r *Role) UpdateName(name string) error {
	if err := validateRoleName(name); err != nil {
		return err
	}

	r.name = strings.TrimSpace(name)
	r.IncrementVersion()

	// 添加角色更新事件
	r.AddDomainEvent(NewRoleUpdatedEvent(r.id.Value(), r.name, r.description, ""))

	return nil
}

// UpdateDescription 更新角色描述
func (r *Role) UpdateDescription(description string) {
	r.description = strings.TrimSpace(description)
	r.IncrementVersion()
}

// Activate 激活角色
func (r *Role) Activate() {
	if !r.isActive {
		r.isActive = true
		r.IncrementVersion()
		r.AddDomainEvent(NewRoleActivatedEvent(r.id.Value(), r.name))
	}
}

// Deactivate 停用角色
func (r *Role) Deactivate() {
	if r.isActive {
		r.isActive = false
		r.IncrementVersion()
		r.AddDomainEvent(NewRoleDeactivatedEvent(r.id.Value(), r.name))
	}
}

// AddPermission 添加权限
func (r *Role) AddPermission(permissionID *PermissionID) error {
	if permissionID == nil {
		return domain.NewValidationError("permission ID cannot be nil")
	}

	// 检查权限是否已存在
	if r.HasPermission(permissionID) {
		return domain.NewBusinessRuleError("permission already assigned to role")
	}

	r.permissions = append(r.permissions, permissionID)
	r.IncrementVersion()

	// 添加权限分配事件
	r.AddDomainEvent(NewPermissionAssignedToRoleEvent(r.id.Value(), permissionID.Value()))

	return nil
}

// RemovePermission 移除权限
func (r *Role) RemovePermission(permissionID *PermissionID) error {
	if permissionID == nil {
		return domain.NewValidationError("permission ID cannot be nil")
	}

	// 查找权限索引
	index := -1
	for i, perm := range r.permissions {
		if perm.Equals(permissionID) {
			index = i
			break
		}
	}

	if index == -1 {
		return domain.NewBusinessRuleError("permission not found in role")
	}

	// 移除权限
	r.permissions = append(r.permissions[:index], r.permissions[index+1:]...)
	r.IncrementVersion()

	// 添加权限移除事件
	r.AddDomainEvent(NewPermissionRemovedFromRoleEvent(r.id.Value(), permissionID.Value()))

	return nil
}

// HasPermission 检查是否拥有指定权限
func (r *Role) HasPermission(permissionID *PermissionID) bool {
	if permissionID == nil {
		return false
	}

	for _, perm := range r.permissions {
		if perm.Equals(permissionID) {
			return true
		}
	}
	return false
}

// ClearPermissions 清空所有权限
func (r *Role) ClearPermissions() {
	if len(r.permissions) > 0 {
		oldPermissions := r.permissions
		r.permissions = make([]*PermissionID, 0)
		r.IncrementVersion()

		// 添加权限清空事件
		permissionIDs := make([]string, len(oldPermissions))
		for i, perm := range oldPermissions {
			permissionIDs[i] = perm.Value()
		}
		r.AddDomainEvent(NewRolePermissionsClearedEvent(r.id.Value(), permissionIDs))
	}
}

// CanBeDeleted 检查角色是否可以被删除
func (r *Role) CanBeDeleted() bool {
	// 业务规则：只有非激活状态的角色才能被删除
	return !r.isActive
}

// validateRoleName 验证角色名称
func validateRoleName(name string) error {
	name = strings.TrimSpace(name)

	if name == "" {
		return domain.NewValidationError("role name cannot be empty")
	}

	if len(name) < 2 {
		return domain.NewValidationError("role name must be at least 2 characters long")
	}

	if len(name) > 100 {
		return domain.NewValidationError("role name cannot exceed 100 characters")
	}

	// 检查是否包含非法字符
	if strings.ContainsAny(name, "<>\"'&") {
		return domain.NewValidationError("role name contains invalid characters")
	}

	return nil
}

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
		return nil, domain.NewValidationError("role ID cannot be empty")
	}

	// 验证UUID格式
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid role ID format")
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
