package domain

import (
	"moeserver/shared/domain"
	"time"
)

// UserCreatedEvent 用户创建事件
type UserCreatedEvent struct {
	*domain.BaseDomainEvent
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

// NewUserCreatedEvent 创建用户创建事件
func NewUserCreatedEvent(userID, username, email string) *UserCreatedEvent {
	return &UserCreatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.created", userID, "User", 1),
		UserID:          userID,
		Username:        username,
		Email:           email,
	}
}

// UserRoleAddedEvent 用户角色添加事件
type UserRoleAddedEvent struct {
	*domain.BaseDomainEvent
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

// NewUserRoleAddedEvent 创建用户角色添加事件
func NewUserRoleAddedEvent(userID, role string) *UserRoleAddedEvent {
	return &UserRoleAddedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.role.added", userID, "User", 1),
		UserID:          userID,
		Role:            role,
	}
}

// UserPasswordChangedEvent 用户密码修改事件
type UserPasswordChangedEvent struct {
	*domain.BaseDomainEvent
	UserID string `json:"user_id"`
}

// NewUserPasswordChangedEvent 创建用户密码修改事件
func NewUserPasswordChangedEvent(userID string) *UserPasswordChangedEvent {
	return &UserPasswordChangedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.password.changed", userID, "User", 1),
		UserID:          userID,
	}
}

// UserEmailChangedEvent 用户邮箱修改事件
type UserEmailChangedEvent struct {
	*domain.BaseDomainEvent
	UserID   string `json:"user_id"`
	OldEmail string `json:"old_email"`
	NewEmail string `json:"new_email"`
}

// NewUserEmailChangedEvent 创建用户邮箱修改事件
func NewUserEmailChangedEvent(userID, oldEmail, newEmail string) *UserEmailChangedEvent {
	return &UserEmailChangedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.email.changed", userID, "User", 1),
		UserID:          userID,
		OldEmail:        oldEmail,
		NewEmail:        newEmail,
	}
}

// UserActivatedEvent 用户激活事件
type UserActivatedEvent struct {
	*domain.BaseDomainEvent
	UserID string `json:"user_id"`
}

// NewUserActivatedEvent 创建用户激活事件
func NewUserActivatedEvent(userID string) *UserActivatedEvent {
	return &UserActivatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.activated", userID, "User", 1),
		UserID:          userID,
	}
}

// UserDeactivatedEvent 用户停用事件
type UserDeactivatedEvent struct {
	*domain.BaseDomainEvent
	UserID string `json:"user_id"`
}

// NewUserDeactivatedEvent 创建用户停用事件
func NewUserDeactivatedEvent(userID string) *UserDeactivatedEvent {
	return &UserDeactivatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.deactivated", userID, "User", 1),
		UserID:          userID,
	}
}

// UserLoggedInEvent 用户登录事件
type UserLoggedInEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	LoginTime time.Time `json:"login_time"`
}

// NewUserLoggedInEvent 创建用户登录事件
func NewUserLoggedInEvent(userID string, loginTime time.Time) *UserLoggedInEvent {
	return &UserLoggedInEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.logged.in", userID, "User", 1),
		UserID:          userID,
		LoginTime:       loginTime,
	}
}
