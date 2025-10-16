package domain

import (
	"time"

	"moeserver/shared/domain"
)

// User 用户聚合根
type User struct {
	*domain.BaseAggregateRoot
	username     *domain.Username
	email        *domain.Email
	passwordHash *domain.Password
	roles        []string
	isActive     bool
	lastLoginAt  *time.Time
}

// NewUser 创建新用户
func NewUser(username *domain.Username, email *domain.Email, passwordHash *domain.Password) (*User, error) {
	if username == nil {
		return nil, domain.NewValidationError("用户名不能为空")
	}

	if email == nil {
		return nil, domain.NewValidationError("邮箱不能为空")
	}

	if passwordHash == nil {
		return nil, domain.NewValidationError("密码哈希不能为空")
	}

	user := &User{
		BaseAggregateRoot: domain.NewBaseAggregateRoot(),
		username:          username,
		email:             email,
		passwordHash:      passwordHash,
		roles:             []string{"User (普通用户)"}, // 修改默认角色名称与RBAC系统保持一致
		isActive:          true,
	}

	// 发布用户创建事件
	user.AddDomainEvent(NewUserCreatedEvent(user.ID(), username.Value(), email.Value()))

	return user, nil
}

// Username 获取用户名
func (u *User) Username() *domain.Username {
	return u.username
}

// Email 获取邮箱
func (u *User) Email() *domain.Email {
	return u.email
}

// PasswordHash 获取密码哈希
func (u *User) PasswordHash() *domain.Password {
	return u.passwordHash
}

// Roles 获取角色列表
func (u *User) Roles() []string {
	return u.roles
}

// IsActive 检查用户是否激活
func (u *User) IsActive() bool {
	return u.isActive
}

// LastLoginAt 获取最后登录时间
func (u *User) LastLoginAt() *time.Time {
	return u.lastLoginAt
}

// HasRole 检查用户是否有指定角色
func (u *User) HasRole(role string) bool {
	for _, r := range u.roles {
		if r == role {
			return true
		}
	}
	return false
}

// HasAnyRole 检查用户是否有任意指定角色
func (u *User) HasAnyRole(roles ...string) bool {
	for _, role := range roles {
		if u.HasRole(role) {
			return true
		}
	}
	return false
}

// AddRole 添加角色
func (u *User) AddRole(role string) error {
	if role == "" {
		return domain.NewValidationError("角色名称不能为空")
	}

	if u.HasRole(role) {
		return domain.NewBusinessRuleError("用户已拥有此角色")
	}

	u.roles = append(u.roles, role)
	u.AddDomainEvent(NewUserRoleAddedEvent(u.ID(), role))

	return nil
}

// ChangePassword 修改密码
func (u *User) ChangePassword(newPasswordHash *domain.Password) error {
	if newPasswordHash == nil {
		return domain.NewValidationError("新密码哈希不能为空")
	}

	if newPasswordHash.Equals(u.passwordHash) {
		return domain.NewBusinessRuleError("新密码必须与当前密码不同")
	}

	u.passwordHash = newPasswordHash
	u.AddDomainEvent(NewUserPasswordChangedEvent(u.ID()))

	return nil
}

// UpdateEmail 更新邮箱
func (u *User) UpdateEmail(newEmail *domain.Email) error {
	if newEmail == nil {
		return domain.NewValidationError("新邮箱不能为空")
	}

	if u.email.Equals(newEmail) {
		return domain.NewBusinessRuleError("新邮箱必须与当前邮箱不同")
	}

	oldEmail := u.email.Value()
	u.email = newEmail

	u.AddDomainEvent(NewUserEmailChangedEvent(u.ID(), oldEmail, newEmail.Value()))

	return nil
}

// Activate 激活用户
func (u *User) Activate() error {
	if u.isActive {
		return domain.NewBusinessRuleError("用户已经处于激活状态")
	}

	u.isActive = true
	u.AddDomainEvent(NewUserActivatedEvent(u.ID()))

	return nil
}

// Deactivate 停用用户
func (u *User) Deactivate() error {
	if !u.isActive {
		return domain.NewBusinessRuleError("用户已经处于停用状态")
	}

	u.isActive = false
	u.AddDomainEvent(NewUserDeactivatedEvent(u.ID()))

	return nil
}

// RecordLogin 记录登录
func (u *User) RecordLogin() {
	now := time.Now()
	u.lastLoginAt = &now
	u.AddDomainEvent(NewUserLoggedInEvent(u.ID(), now))
}

// ReconstructUser 重建用户对象（从数据库加载时使用，不触发领域事件）
func ReconstructUser(id string, username *domain.Username, email *domain.Email, passwordHash *domain.Password, roles []string, isActive bool, lastLoginAt *time.Time) *User {
	baseAggregate := domain.NewBaseAggregateRootWithID(id)
	return &User{
		BaseAggregateRoot: baseAggregate,
		username:          username,
		email:             email,
		passwordHash:      passwordHash,
		roles:             roles,
		isActive:          isActive,
		lastLoginAt:       lastLoginAt,
	}
}
