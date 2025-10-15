package domain

import (
	"time"

	"moeserver/shared/domain"
)

// SessionCreatedEvent 会话创建事件
type SessionCreatedEvent struct {
	*domain.BaseDomainEvent
	SessionID string `json:"session_id"`
	UserID    string `json:"user_id"`
}

// NewSessionCreatedEvent 创建会话创建事件
func NewSessionCreatedEvent(sessionID, userID string) *SessionCreatedEvent {
	return &SessionCreatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("session.created", sessionID, "Session", 1),
		SessionID:       sessionID,
		UserID:          userID,
	}
}

// SessionRefreshedEvent 会话刷新事件
type SessionRefreshedEvent struct {
	*domain.BaseDomainEvent
	SessionID   string `json:"session_id"`
	UserID      string `json:"user_id"`
	OldJWTToken string `json:"old_jwt_token"`
	NewJWTToken string `json:"new_jwt_token"`
}

// NewSessionRefreshedEvent 创建会话刷新事件
func NewSessionRefreshedEvent(sessionID, userID, oldJWTToken, newJWTToken string) *SessionRefreshedEvent {
	return &SessionRefreshedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("session.refreshed", sessionID, "Session", 1),
		SessionID:       sessionID,
		UserID:          userID,
		OldJWTToken:     oldJWTToken,
		NewJWTToken:     newJWTToken,
	}
}

// SessionInvalidatedEvent 会话失效事件
type SessionInvalidatedEvent struct {
	*domain.BaseDomainEvent
	SessionID string `json:"session_id"`
	UserID    string `json:"user_id"`
}

// NewSessionInvalidatedEvent 创建会话失效事件
func NewSessionInvalidatedEvent(sessionID, userID string) *SessionInvalidatedEvent {
	return &SessionInvalidatedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("session.invalidated", sessionID, "Session", 1),
		SessionID:       sessionID,
		UserID:          userID,
	}
}

// SessionExtendedEvent 会话延长事件
type SessionExtendedEvent struct {
	*domain.BaseDomainEvent
	SessionID    string    `json:"session_id"`
	UserID       string    `json:"user_id"`
	NewExpiresAt time.Time `json:"new_expires_at"`
}

// NewSessionExtendedEvent 创建会话延长事件
func NewSessionExtendedEvent(sessionID, userID string, newExpiresAt time.Time) *SessionExtendedEvent {
	return &SessionExtendedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("session.extended", sessionID, "Session", 1),
		SessionID:       sessionID,
		UserID:          userID,
		NewExpiresAt:    newExpiresAt,
	}
}

// TokenBlacklistedEvent 令牌加入黑名单事件
type TokenBlacklistedEvent struct {
	*domain.BaseDomainEvent
	TokenHash string `json:"token_hash"`
	Reason    string `json:"reason"`
	UserID    string `json:"user_id,omitempty"`
}

// NewTokenBlacklistedEvent 创建令牌黑名单事件
func NewTokenBlacklistedEvent(tokenHash, reason, userID string) *TokenBlacklistedEvent {
	return &TokenBlacklistedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("token.blacklisted", tokenHash, "AuthToken", 1),
		TokenHash:       tokenHash,
		Reason:          reason,
		UserID:          userID,
	}
}

// UserLoggedInEvent 用户登录事件
type UserLoggedInEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	SessionID string    `json:"session_id"`
	LoginTime time.Time `json:"login_time"`
	ClientIP  string    `json:"client_ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
}

// NewUserLoggedInEvent 创建用户登录事件
func NewUserLoggedInEvent(userID, sessionID, clientIP, userAgent string) *UserLoggedInEvent {
	return &UserLoggedInEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.logged_in", userID, "User", 1),
		UserID:          userID,
		SessionID:       sessionID,
		LoginTime:       time.Now(),
		ClientIP:        clientIP,
		UserAgent:       userAgent,
	}
}

// UserLoggedOutEvent 用户登出事件
type UserLoggedOutEvent struct {
	*domain.BaseDomainEvent
	UserID     string    `json:"user_id"`
	SessionID  string    `json:"session_id"`
	LogoutTime time.Time `json:"logout_time"`
	Reason     string    `json:"reason,omitempty"`
}

// NewUserLoggedOutEvent 创建用户登出事件
func NewUserLoggedOutEvent(userID, sessionID, reason string) *UserLoggedOutEvent {
	return &UserLoggedOutEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("user.logged_out", userID, "User", 1),
		UserID:          userID,
		SessionID:       sessionID,
		LogoutTime:      time.Now(),
		Reason:          reason,
	}
}

// AuthenticationFailedEvent 认证失败事件
type AuthenticationFailedEvent struct {
	*domain.BaseDomainEvent
	Username  string    `json:"username"`
	ClientIP  string    `json:"client_ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	Reason    string    `json:"reason"`
	Timestamp time.Time `json:"timestamp"`
}

// NewAuthenticationFailedEvent 创建认证失败事件
func NewAuthenticationFailedEvent(username, clientIP, userAgent, reason string) *AuthenticationFailedEvent {
	return &AuthenticationFailedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("authentication.failed", username, "Authentication", 1),
		Username:        username,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		Reason:          reason,
		Timestamp:       time.Now(),
	}
}