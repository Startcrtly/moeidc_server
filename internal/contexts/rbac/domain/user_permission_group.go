package domain

import (
	"time"

	"moeserver/shared/domain"

	"github.com/google/uuid"
)

// UserPermissionGroup 用户权限组聚合根
type UserPermissionGroup struct {
	*domain.BaseAggregateRoot
	id                *UserPermissionGroupID
	userID            *UserID
	permissionGroupID *PermissionGroupID
	assignedBy        *UserID
	assignedAt        time.Time
	expiresAt         *time.Time
	isActive          bool
}

// NewUserPermissionGroup 创建新的用户权限组分配
func NewUserPermissionGroup(userID *UserID, permissionGroupID *PermissionGroupID, assignedBy *UserID, expiresAt *time.Time) (*UserPermissionGroup, error) {
	if userID == nil {
		return nil, domain.NewValidationError("user ID cannot be nil")
	}

	if permissionGroupID == nil {
		return nil, domain.NewValidationError("permission group ID cannot be nil")
	}

	if assignedBy == nil {
		return nil, domain.NewValidationError("assigned by user ID cannot be nil")
	}

	// 验证过期时间
	if err := validateExpirationTime(expiresAt); err != nil {
		return nil, err
	}

	userPermissionGroup := &UserPermissionGroup{
		BaseAggregateRoot: domain.NewBaseAggregateRoot(),
		id:                NewUserPermissionGroupID(),
		userID:            userID,
		permissionGroupID: permissionGroupID,
		assignedBy:        assignedBy,
		assignedAt:        time.Now(),
		expiresAt:         expiresAt,
		isActive:          true,
	}

	// 添加用户权限组分配事件
	userPermissionGroup.AddDomainEvent(NewUserPermissionGroupAssignedEvent(
		userPermissionGroup.userID.Value(),
		userPermissionGroup.permissionGroupID.Value(),
		userPermissionGroup.assignedBy.Value(),
		userPermissionGroup.assignedAt,
		userPermissionGroup.expiresAt,
	))

	return userPermissionGroup, nil
}

// NewUserPermissionGroupFromRepository 从仓储创建用户权限组（用于重建聚合根）
func NewUserPermissionGroupFromRepository(id, userID, permissionGroupID, assignedBy string, assignedAt time.Time, expiresAt *time.Time, isActive bool) (*UserPermissionGroup, error) {
	userPermissionGroupID, err := NewUserPermissionGroupIDFromString(id)
	if err != nil {
		return nil, err
	}

	userIDObj, err := NewUserIDFromString(userID)
	if err != nil {
		return nil, err
	}

	permissionGroupIDObj, err := NewPermissionGroupIDFromString(permissionGroupID)
	if err != nil {
		return nil, err
	}

	assignedByObj, err := NewUserIDFromString(assignedBy)
	if err != nil {
		return nil, err
	}

	baseEntity := domain.NewBaseEntityWithID(id)
	baseEntity.SetCreatedAt(assignedAt)

	userPermissionGroup := &UserPermissionGroup{
		BaseAggregateRoot: &domain.BaseAggregateRoot{
			BaseEntity: baseEntity,
		},
		id:                userPermissionGroupID,
		userID:            userIDObj,
		permissionGroupID: permissionGroupIDObj,
		assignedBy:        assignedByObj,
		assignedAt:        assignedAt,
		expiresAt:         expiresAt,
		isActive:          isActive,
	}

	return userPermissionGroup, nil
}

// UserPermissionGroupID 获取用户权限组ID
func (upg *UserPermissionGroup) UserPermissionGroupID() *UserPermissionGroupID {
	return upg.id
}

// UserID 获取用户ID
func (upg *UserPermissionGroup) UserID() *UserID {
	return upg.userID
}

// PermissionGroupID 获取权限组ID
func (upg *UserPermissionGroup) PermissionGroupID() *PermissionGroupID {
	return upg.permissionGroupID
}

// AssignedBy 获取分配者ID
func (upg *UserPermissionGroup) AssignedBy() *UserID {
	return upg.assignedBy
}

// AssignedAt 获取分配时间
func (upg *UserPermissionGroup) AssignedAt() time.Time {
	return upg.assignedAt
}

// ExpiresAt 获取过期时间
func (upg *UserPermissionGroup) ExpiresAt() *time.Time {
	return upg.expiresAt
}

// IsActive 获取激活状态
func (upg *UserPermissionGroup) IsActive() bool {
	return upg.isActive && !upg.IsExpired() && !upg.IsDeleted()
}

// IsExpired 检查权限组分配是否已过期
func (upg *UserPermissionGroup) IsExpired() bool {
	if upg.expiresAt == nil {
		return false // 永不过期
	}
	return time.Now().After(*upg.expiresAt)
}

// WillExpireWithin 检查权限组分配是否将在指定时间内过期
func (upg *UserPermissionGroup) WillExpireWithin(duration time.Duration) bool {
	if upg.expiresAt == nil {
		return false // 永不过期
	}
	return time.Now().Add(duration).After(*upg.expiresAt)
}

// ExtendExpiration 延长过期时间
func (upg *UserPermissionGroup) ExtendExpiration(newExpiresAt *time.Time) error {
	if err := validateExpirationTime(newExpiresAt); err != nil {
		return err
	}

	// 业务规则：只能延长过期时间，不能缩短
	if newExpiresAt != nil && upg.expiresAt != nil && newExpiresAt.Before(*upg.expiresAt) {
		return domain.NewBusinessRuleError("cannot shorten expiration time")
	}

	upg.expiresAt = newExpiresAt
	upg.IncrementVersion()

	return nil
}

// Deactivate 停用权限组分配
func (upg *UserPermissionGroup) Deactivate() {
	if upg.isActive {
		upg.isActive = false
		upg.IncrementVersion()

		// 添加用户权限组停用事件
		upg.AddDomainEvent(NewUserPermissionGroupDeactivatedEvent(
			upg.userID.Value(),
			upg.permissionGroupID.Value(),
			time.Now(),
		))
	}
}

// Activate 激活权限组分配
func (upg *UserPermissionGroup) Activate() {
	if !upg.isActive {
		upg.isActive = true
		upg.IncrementVersion()

		// 添加用户权限组激活事件
		upg.AddDomainEvent(NewUserPermissionGroupActivatedEvent(
			upg.userID.Value(),
			upg.permissionGroupID.Value(),
			time.Now(),
		))
	}
}

// MarkAsExpired 标记为已过期
func (upg *UserPermissionGroup) MarkAsExpired() {
	if !upg.IsExpired() {
		now := time.Now()
		upg.expiresAt = &now
		upg.IncrementVersion()

		// 添加用户权限组过期事件
		upg.AddDomainEvent(NewUserPermissionGroupExpiredEvent(
			upg.userID.Value(),
			upg.permissionGroupID.Value(),
			now,
		))
	}
}

// Remove 移除用户权限组分配
func (upg *UserPermissionGroup) Remove(removedBy *UserID) error {
	if removedBy == nil {
		return domain.NewValidationError("removed by user ID cannot be nil")
	}

	upg.MarkAsDeleted()

	// 添加用户权限组移除事件
	upg.AddDomainEvent(NewUserPermissionGroupRemovedEvent(
		upg.userID.Value(),
		upg.permissionGroupID.Value(),
		removedBy.Value(),
		time.Now(),
	))

	return nil
}

// GetRemainingTime 获取剩余有效时间
func (upg *UserPermissionGroup) GetRemainingTime() *time.Duration {
	if upg.expiresAt == nil {
		return nil // 永不过期
	}

	if upg.IsExpired() {
		zero := time.Duration(0)
		return &zero
	}

	remaining := time.Until(*upg.expiresAt)
	return &remaining
}

// CanInheritPermissions 检查是否可以继承权限
func (upg *UserPermissionGroup) CanInheritPermissions() bool {
	return upg.IsActive()
}

// IsSameAssignment 检查是否为相同的权限组分配
func (upg *UserPermissionGroup) IsSameAssignment(userID *UserID, permissionGroupID *PermissionGroupID) bool {
	if userID == nil || permissionGroupID == nil {
		return false
	}
	return upg.userID.Equals(userID) && upg.permissionGroupID.Equals(permissionGroupID)
}

// GetAssignmentDuration 获取分配持续时间
func (upg *UserPermissionGroup) GetAssignmentDuration() time.Duration {
	if upg.expiresAt == nil {
		return time.Since(upg.assignedAt) // 从分配时间到现在
	}
	return upg.expiresAt.Sub(upg.assignedAt)
}

// IsTemporary 检查是否为临时分配
func (upg *UserPermissionGroup) IsTemporary() bool {
	return upg.expiresAt != nil
}

// IsPermanent 检查是否为永久分配
func (upg *UserPermissionGroup) IsPermanent() bool {
	return upg.expiresAt == nil
}

// UserPermissionGroupID 用户权限组ID值对象
type UserPermissionGroupID struct {
	value string
}

// NewUserPermissionGroupID 创建新的用户权限组ID
func NewUserPermissionGroupID() *UserPermissionGroupID {
	return &UserPermissionGroupID{
		value: uuid.New().String(),
	}
}

// NewUserPermissionGroupIDFromString 从字符串创建用户权限组ID
func NewUserPermissionGroupIDFromString(id string) (*UserPermissionGroupID, error) {
	if id == "" {
		return nil, domain.NewValidationError("user permission group ID cannot be empty")
	}

	// 验证UUID格式
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid user permission group ID format")
	}

	return &UserPermissionGroupID{value: id}, nil
}

// Value 获取用户权限组ID值
func (upg *UserPermissionGroupID) Value() string {
	return upg.value
}

// String 实现Stringer接口
func (upg *UserPermissionGroupID) String() string {
	return upg.value
}

// Equals 比较两个用户权限组ID是否相等
func (upg *UserPermissionGroupID) Equals(other *UserPermissionGroupID) bool {
	if other == nil {
		return false
	}
	return upg.value == other.value
}
