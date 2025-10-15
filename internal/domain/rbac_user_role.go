package domain

import (
	"time"
)

// UserRole 用户角色聚合根
type UserRole struct {
	*BaseAggregateRoot
	id         *UserRoleID
	userID     *UserID
	roleID     *RoleID
	assignedBy *UserID
	assignedAt time.Time
	expiresAt  *time.Time
}

// NewUserRole 创建新的用户角色分配
func NewUserRole(userID *UserID, roleID *RoleID, assignedBy *UserID, expiresAt *time.Time) (*UserRole, error) {
	if userID == nil {
		return nil, NewValidationError("user ID cannot be nil")
	}

	if roleID == nil {
		return nil, NewValidationError("role ID cannot be nil")
	}

	if assignedBy == nil {
		return nil, NewValidationError("assigned by user ID cannot be nil")
	}

	// 验证过期时间
	if err := validateExpirationTime(expiresAt); err != nil {
		return nil, err
	}

	userRole := &UserRole{
		BaseAggregateRoot: NewBaseAggregateRoot(),
		id:                NewUserRoleID(),
		userID:            userID,
		roleID:            roleID,
		assignedBy:        assignedBy,
		assignedAt:        time.Now(),
		expiresAt:         expiresAt,
	}

	// 添加用户角色分配事件
	userRole.AddDomainEvent(NewUserRoleAssignedEvent(
		userRole.id.Value(),
		userRole.userID.Value(),
		userRole.roleID.Value(),
		userRole.assignedBy.Value(),
		userRole.expiresAt,
	))

	return userRole, nil
}

// NewUserRoleFromRepository 从仓储创建用户角色（用于重建聚合根）
func NewUserRoleFromRepository(id, userID, roleID, assignedBy string, assignedAt time.Time, expiresAt *time.Time) (*UserRole, error) {
	userRoleID, err := NewUserRoleIDFromString(id)
	if err != nil {
		return nil, err
	}

	userIDObj, err := NewUserIDFromString(userID)
	if err != nil {
		return nil, err
	}

	roleIDObj, err := NewRoleIDFromString(roleID)
	if err != nil {
		return nil, err
	}

	assignedByObj, err := NewUserIDFromString(assignedBy)
	if err != nil {
		return nil, err
	}

	baseEntity := NewBaseEntityWithID(id)
	baseEntity.SetCreatedAt(assignedAt)

	userRole := &UserRole{
		BaseAggregateRoot: &BaseAggregateRoot{
			BaseEntity:        baseEntity,
			domainEvents:      make([]DomainEvent, 0),
			uncommittedEvents: make([]DomainEvent, 0),
		},
		id:         userRoleID,
		userID:     userIDObj,
		roleID:     roleIDObj,
		assignedBy: assignedByObj,
		assignedAt: assignedAt,
		expiresAt:  expiresAt,
	}

	return userRole, nil
}

// UserRoleID 获取用户角色ID
func (ur *UserRole) UserRoleID() *UserRoleID {
	return ur.id
}

// UserID 获取用户ID
func (ur *UserRole) UserID() *UserID {
	return ur.userID
}

// RoleID 获取角色ID
func (ur *UserRole) RoleID() *RoleID {
	return ur.roleID
}

// AssignedBy 获取分配者ID
func (ur *UserRole) AssignedBy() *UserID {
	return ur.assignedBy
}

// AssignedAt 获取分配时间
func (ur *UserRole) AssignedAt() time.Time {
	return ur.assignedAt
}

// ExpiresAt 获取过期时间
func (ur *UserRole) ExpiresAt() *time.Time {
	return ur.expiresAt
}

// IsExpired 检查角色是否已过期
func (ur *UserRole) IsExpired() bool {
	if ur.expiresAt == nil {
		return false // 永不过期
	}
	return time.Now().After(*ur.expiresAt)
}

// IsActive 检查角色分配是否有效
func (ur *UserRole) IsActive() bool {
	return !ur.IsExpired() && !ur.IsDeleted()
}

// WillExpireWithin 检查角色是否将在指定时间内过期
func (ur *UserRole) WillExpireWithin(duration time.Duration) bool {
	if ur.expiresAt == nil {
		return false // 永不过期
	}
	return time.Now().Add(duration).After(*ur.expiresAt)
}

// ExtendExpiration 延长过期时间
func (ur *UserRole) ExtendExpiration(newExpiresAt *time.Time) error {
	if err := validateExpirationTime(newExpiresAt); err != nil {
		return err
	}

	// 业务规则：只能延长过期时间，不能缩短
	if newExpiresAt != nil && ur.expiresAt != nil && newExpiresAt.Before(*ur.expiresAt) {
		return NewBusinessRuleError("cannot shorten expiration time")
	}

	ur.expiresAt = newExpiresAt
	ur.IncrementVersion()

	return nil
}

// RemovePermanent 永久移除角色分配
func (ur *UserRole) RemovePermanent() {
	ur.expiresAt = &time.Time{} // 设置为零值表示立即过期
	ur.IncrementVersion()
}

// MarkAsExpired 标记为已过期
func (ur *UserRole) MarkAsExpired() {
	if !ur.IsExpired() {
		now := time.Now()
		ur.expiresAt = &now
		ur.IncrementVersion()

		// 添加用户角色过期事件
		ur.AddDomainEvent(NewUserRoleExpiredEvent(
			ur.id.Value(),
			ur.userID.Value(),
			ur.roleID.Value(),
		))
	}
}

// Remove 移除用户角色分配
func (ur *UserRole) Remove(removedBy *UserID) error {
	if removedBy == nil {
		return NewValidationError("removed by user ID cannot be nil")
	}

	ur.MarkAsDeleted()

	// 添加用户角色移除事件
	ur.AddDomainEvent(NewUserRoleRemovedEvent(
		ur.id.Value(),
		ur.userID.Value(),
		ur.roleID.Value(),
		removedBy.Value(),
	))

	return nil
}

// GetRemainingTime 获取剩余有效时间
func (ur *UserRole) GetRemainingTime() *time.Duration {
	if ur.expiresAt == nil {
		return nil // 永不过期
	}

	if ur.IsExpired() {
		zero := time.Duration(0)
		return &zero
	}

	remaining := time.Until(*ur.expiresAt)
	return &remaining
}

// CanInheritPermissions 检查是否可以继承权限
func (ur *UserRole) CanInheritPermissions() bool {
	return ur.IsActive()
}

// IsSameAssignment 检查是否为相同的角色分配
func (ur *UserRole) IsSameAssignment(userID *UserID, roleID *RoleID) bool {
	if userID == nil || roleID == nil {
		return false
	}
	return ur.userID.Equals(userID) && ur.roleID.Equals(roleID)
}

// GetAssignmentDuration 获取分配持续时间
func (ur *UserRole) GetAssignmentDuration() time.Duration {
	if ur.expiresAt == nil {
		return time.Since(ur.assignedAt) // 从分配时间到现在
	}
	return ur.expiresAt.Sub(ur.assignedAt)
}

// IsTemporary 检查是否为临时分配
func (ur *UserRole) IsTemporary() bool {
	return ur.expiresAt != nil
}

// IsPermanent 检查是否为永久分配
func (ur *UserRole) IsPermanent() bool {
	return ur.expiresAt == nil
}

// validateExpirationTime 验证过期时间
func validateExpirationTime(expiresAt *time.Time) error {
	if expiresAt == nil {
		return nil // 允许永不过期
	}

	// 过期时间不能是过去的时间
	if expiresAt.Before(time.Now()) {
		return NewValidationError("expiration time cannot be in the past")
	}

	// 过期时间不能超过10年
	maxExpiration := time.Now().AddDate(10, 0, 0)
	if expiresAt.After(maxExpiration) {
		return NewValidationError("expiration time cannot exceed 10 years from now")
	}

	return nil
}
