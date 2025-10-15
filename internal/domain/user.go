package domain

import (
	"time"
)

// User 用户聚合根
type User struct {
	*BaseAggregateRoot
	username     string
	email        *Email
	passwordHash string
	roles        []string
	isActive     bool
	lastLoginAt  *time.Time
}

// NewUser 创建新用户
func NewUser(username string, email *Email, passwordHash string) (*User, error) {
	if username == "" {
		return nil, NewValidationError("用户名不能为空")
	}
	
	if email == nil {
		return nil, NewValidationError("邮箱不能为空")
	}
	
	if passwordHash == "" {
		return nil, NewValidationError("密码哈希不能为空")
	}
	
	user := &User{
		BaseAggregateRoot: NewBaseAggregateRoot(),
		username:          username,
		email:            email,
		passwordHash:     passwordHash,
		roles:            []string{"User (普通用户)"}, // 修改默认角色名称与RBAC系统保持一致
		isActive:         true,
	}
	
	// 发布用户创建事件
	user.AddDomainEvent(NewUserCreatedEvent(user.ID(), username, email.Value()))
	
	return user, nil
}

// Username 获取用户名
func (u *User) Username() string {
	return u.username
}

// Email 获取邮箱
func (u *User) Email() *Email {
	return u.email
}

// PasswordHash 获取密码哈希
func (u *User) PasswordHash() string {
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
		return NewValidationError("角色名称不能为空")
	}
	
	if u.HasRole(role) {
		return NewBusinessRuleError("用户已拥有此角色")
	}
	
	u.roles = append(u.roles, role)
	u.AddDomainEvent(NewUserRoleAddedEvent(u.ID(), role))
	
	return nil
}

// ChangePassword 修改密码
func (u *User) ChangePassword(newPasswordHash string) error {
	if newPasswordHash == "" {
		return NewValidationError("新密码哈希不能为空")
	}
	
	if newPasswordHash == u.passwordHash {
		return NewBusinessRuleError("新密码必须与当前密码不同")
	}
	
	u.passwordHash = newPasswordHash
	u.AddDomainEvent(NewUserPasswordChangedEvent(u.ID()))
	
	return nil
}

// UpdateEmail 更新邮箱
func (u *User) UpdateEmail(newEmail *Email) error {
	if newEmail == nil {
		return NewValidationError("新邮箱不能为空")
	}
	
	if u.email.Value() == newEmail.Value() {
		return NewBusinessRuleError("新邮箱必须与当前邮箱不同")
	}
	
	oldEmail := u.email.Value()
	u.email = newEmail
	
	u.AddDomainEvent(NewUserEmailChangedEvent(u.ID(), oldEmail, newEmail.Value()))
	
	return nil
}

// Activate 激活用户
func (u *User) Activate() error {
	if u.isActive {
		return NewBusinessRuleError("用户已经处于激活状态")
	}
	
	u.isActive = true
	u.AddDomainEvent(NewUserActivatedEvent(u.ID()))
	
	return nil
}

// Deactivate 停用用户
func (u *User) Deactivate() error {
	if !u.isActive {
		return NewBusinessRuleError("用户已经处于停用状态")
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
func ReconstructUser(id, username string, email *Email, passwordHash string, roles []string, isActive bool, lastLoginAt *time.Time) *User {
	return &User{
		BaseAggregateRoot: NewBaseAggregateRootWithID(id),
		username:          username,
		email:            email,
		passwordHash:     passwordHash,
		roles:            roles,
		isActive:         isActive,
		lastLoginAt:      lastLoginAt,
	}
}