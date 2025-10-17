package domain

import (
	"strings"
	"time"

	"moeserver/shared/domain"

	"github.com/google/uuid"
)

// PermissionGroup 权限组聚合根
type PermissionGroup struct {
	*domain.BaseAggregateRoot
	id          *PermissionGroupID
	name        string
	description string
	parentID    *PermissionGroupID
	roles       []*RoleID
	isActive    bool
}

// NewPermissionGroup 创建新权限组
func NewPermissionGroup(name, description string, parentID *PermissionGroupID) (*PermissionGroup, error) {
	if err := validatePermissionGroupName(name); err != nil {
		return nil, err
	}

	group := &PermissionGroup{
		BaseAggregateRoot: domain.NewBaseAggregateRoot(),
		id:                NewPermissionGroupID(),
		name:              strings.TrimSpace(name),
		description:       strings.TrimSpace(description),
		parentID:          parentID,
		roles:             make([]*RoleID, 0),
		isActive:          true,
	}

	// 添加权限组创建事件
	group.AddDomainEvent(NewPermissionGroupCreatedEvent(group.id.Value(), group.name, group.description))

	return group, nil
}

// NewPermissionGroupFromRepository 从仓储创建权限组（用于重建聚合根）
func NewPermissionGroupFromRepository(id, name, description string, parentID *string, roles []string, isActive bool, createdAt, updatedAt time.Time) (*PermissionGroup, error) {
	groupID, err := NewPermissionGroupIDFromString(id)
	if err != nil {
		return nil, err
	}

	if err := validatePermissionGroupName(name); err != nil {
		return nil, err
	}

	var parentGroupID *PermissionGroupID
	if parentID != nil && *parentID != "" {
		parentGroupID, err = NewPermissionGroupIDFromString(*parentID)
		if err != nil {
			return nil, err
		}
	}

	// 转换角色ID列表
	roleIDs := make([]*RoleID, 0, len(roles))
	for _, roleID := range roles {
		roleIDObj, err := NewRoleIDFromString(roleID)
		if err != nil {
			return nil, err
		}
		roleIDs = append(roleIDs, roleIDObj)
	}

	baseEntity := domain.NewBaseEntityWithID(id)
	baseEntity.SetCreatedAt(createdAt)
	baseEntity.SetUpdatedAt(updatedAt)

	group := &PermissionGroup{
		BaseAggregateRoot: &domain.BaseAggregateRoot{
			BaseEntity: baseEntity,
		},
		id:          groupID,
		name:        name,
		description: description,
		parentID:    parentGroupID,
		roles:       roleIDs,
		isActive:    isActive,
	}

	return group, nil
}

// PermissionGroupID 获取权限组ID
func (pg *PermissionGroup) PermissionGroupID() *PermissionGroupID {
	return pg.id
}

// Name 获取权限组名称
func (pg *PermissionGroup) Name() string {
	return pg.name
}

// Description 获取权限组描述
func (pg *PermissionGroup) Description() string {
	return pg.description
}

// ParentID 获取父权限组ID
func (pg *PermissionGroup) ParentID() *PermissionGroupID {
	return pg.parentID
}

// Roles 获取角色列表
func (pg *PermissionGroup) Roles() []*RoleID {
	// 返回副本以防止外部修改
	roles := make([]*RoleID, len(pg.roles))
	copy(roles, pg.roles)
	return roles
}

// IsActive 检查权限组是否激活
func (pg *PermissionGroup) IsActive() bool {
	return pg.isActive
}

// UpdateName 更新权限组名称
func (pg *PermissionGroup) UpdateName(name string) error {
	if err := validatePermissionGroupName(name); err != nil {
		return err
	}

	pg.name = strings.TrimSpace(name)
	pg.IncrementVersion()

	// 添加权限组更新事件
	pg.AddDomainEvent(NewPermissionGroupUpdatedEvent(pg.id.Value(), pg.name, pg.description))

	return nil
}

// UpdateDescription 更新权限组描述
func (pg *PermissionGroup) UpdateDescription(description string) {
	pg.description = strings.TrimSpace(description)
	pg.IncrementVersion()
}

// SetParent 设置父权限组
func (pg *PermissionGroup) SetParent(parentID *PermissionGroupID) error {
	// 检查是否会形成循环引用
	if parentID != nil && parentID.Equals(pg.id) {
		return domain.NewBusinessRuleError("permission group cannot be its own parent")
	}

	pg.parentID = parentID
	pg.IncrementVersion()

	return nil
}

// Activate 激活权限组
func (pg *PermissionGroup) Activate() {
	if !pg.isActive {
		pg.isActive = true
		pg.IncrementVersion()
		pg.AddDomainEvent(NewPermissionGroupActivatedEvent(pg.id.Value(), pg.name))
	}
}

// Deactivate 停用权限组
func (pg *PermissionGroup) Deactivate() {
	if pg.isActive {
		pg.isActive = false
		pg.IncrementVersion()
		pg.AddDomainEvent(NewPermissionGroupDeactivatedEvent(pg.id.Value(), pg.name))
	}
}

// AddRole 添加角色到权限组
func (pg *PermissionGroup) AddRole(roleID *RoleID) error {
	if roleID == nil {
		return domain.NewValidationError("role ID cannot be nil")
	}

	// 检查角色是否已存在
	if pg.HasRole(roleID) {
		return domain.NewBusinessRuleError("role already assigned to permission group")
	}

	pg.roles = append(pg.roles, roleID)
	pg.IncrementVersion()

	// 添加角色分配事件
	pg.AddDomainEvent(NewRoleAssignedToPermissionGroupEvent(pg.id.Value(), roleID.Value()))

	return nil
}

// RemoveRole 从权限组移除角色
func (pg *PermissionGroup) RemoveRole(roleID *RoleID) error {
	if roleID == nil {
		return domain.NewValidationError("role ID cannot be nil")
	}

	// 查找角色索引
	index := -1
	for i, role := range pg.roles {
		if role.Equals(roleID) {
			index = i
			break
		}
	}

	if index == -1 {
		return domain.NewBusinessRuleError("role not found in permission group")
	}

	// 移除角色
	pg.roles = append(pg.roles[:index], pg.roles[index+1:]...)
	pg.IncrementVersion()

	// 添加角色移除事件
	pg.AddDomainEvent(NewRoleRemovedFromPermissionGroupEvent(pg.id.Value(), roleID.Value()))

	return nil
}

// HasRole 检查是否包含指定角色
func (pg *PermissionGroup) HasRole(roleID *RoleID) bool {
	if roleID == nil {
		return false
	}

	for _, role := range pg.roles {
		if role.Equals(roleID) {
			return true
		}
	}
	return false
}

// ClearRoles 清空所有角色
func (pg *PermissionGroup) ClearRoles() {
	if len(pg.roles) > 0 {
		oldRoles := pg.roles
		pg.roles = make([]*RoleID, 0)
		pg.IncrementVersion()

		// 添加角色清空事件
		roleIDs := make([]string, len(oldRoles))
		for i, role := range oldRoles {
			roleIDs[i] = role.Value()
		}
		pg.AddDomainEvent(NewPermissionGroupRolesClearedEvent(pg.id.Value(), roleIDs))
	}
}

// CanBeDeleted 检查权限组是否可以被删除
func (pg *PermissionGroup) CanBeDeleted() bool {
	// 业务规则：只有非激活状态的权限组才能被删除
	return !pg.isActive
}

// IsRoot 检查是否为根权限组
func (pg *PermissionGroup) IsRoot() bool {
	return pg.parentID == nil
}

// HasParent 检查是否有父权限组
func (pg *PermissionGroup) HasParent() bool {
	return pg.parentID != nil
}

// GetRoleCount 获取角色数量
func (pg *PermissionGroup) GetRoleCount() int {
	return len(pg.roles)
}

// IsEmpty 检查权限组是否为空（没有角色）
func (pg *PermissionGroup) IsEmpty() bool {
	return len(pg.roles) == 0
}

// validatePermissionGroupName 验证权限组名称
func validatePermissionGroupName(name string) error {
	name = strings.TrimSpace(name)

	if name == "" {
		return domain.NewValidationError("permission group name cannot be empty")
	}

	if len(name) < 2 {
		return domain.NewValidationError("permission group name must be at least 2 characters long")
	}

	if len(name) > 100 {
		return domain.NewValidationError("permission group name cannot exceed 100 characters")
	}

	// 检查是否包含非法字符
	if strings.ContainsAny(name, "<>\"'&") {
		return domain.NewValidationError("permission group name contains invalid characters")
	}

	return nil
}

// PermissionGroupID 权限组ID值对象
type PermissionGroupID struct {
	value string
}

// NewPermissionGroupID 创建新的权限组ID
func NewPermissionGroupID() *PermissionGroupID {
	return &PermissionGroupID{
		value: uuid.New().String(),
	}
}

// NewPermissionGroupIDFromString 从字符串创建权限组ID
func NewPermissionGroupIDFromString(id string) (*PermissionGroupID, error) {
	if id == "" {
		return nil, domain.NewValidationError("permission group ID cannot be empty")
	}

	// 验证UUID格式
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid permission group ID format")
	}

	return &PermissionGroupID{value: id}, nil
}

// Value 获取权限组ID值
func (pg *PermissionGroupID) Value() string {
	return pg.value
}

// String 实现Stringer接口
func (pg *PermissionGroupID) String() string {
	return pg.value
}

// Equals 比较两个权限组ID是否相等
func (pg *PermissionGroupID) Equals(other *PermissionGroupID) bool {
	if other == nil {
		return false
	}
	return pg.value == other.value
}