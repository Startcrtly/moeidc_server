package domain

import "time"

// SessionCreatedEvent 会话创建事件
type SessionCreatedEvent struct {
	*BaseDomainEvent
	SessionID string `json:"session_id"`
	UserID    string `json:"user_id"`
}

// NewSessionCreatedEvent 创建会话创建事件
func NewSessionCreatedEvent(sessionID, userID string) *SessionCreatedEvent {
	return &SessionCreatedEvent{
		BaseDomainEvent: NewBaseDomainEvent("session.created", sessionID, "Session", 1),
		SessionID:       sessionID,
		UserID:          userID,
	}
}

// SessionRefreshedEvent 会话刷新事件
type SessionRefreshedEvent struct {
	*BaseDomainEvent
	SessionID   string `json:"session_id"`
	UserID      string `json:"user_id"`
	OldJWTToken string `json:"old_jwt_token"`
	NewJWTToken string `json:"new_jwt_token"`
}

// NewSessionRefreshedEvent 创建会话刷新事件
func NewSessionRefreshedEvent(sessionID, userID, oldJWTToken, newJWTToken string) *SessionRefreshedEvent {
	return &SessionRefreshedEvent{
		BaseDomainEvent: NewBaseDomainEvent("session.refreshed", sessionID, "Session", 1),
		SessionID:       sessionID,
		UserID:          userID,
		OldJWTToken:     oldJWTToken,
		NewJWTToken:     newJWTToken,
	}
}

// SessionInvalidatedEvent 会话失效事件
type SessionInvalidatedEvent struct {
	*BaseDomainEvent
	SessionID string `json:"session_id"`
	UserID    string `json:"user_id"`
}

// NewSessionInvalidatedEvent 创建会话失效事件
func NewSessionInvalidatedEvent(sessionID, userID string) *SessionInvalidatedEvent {
	return &SessionInvalidatedEvent{
		BaseDomainEvent: NewBaseDomainEvent("session.invalidated", sessionID, "Session", 1),
		SessionID:       sessionID,
		UserID:          userID,
	}
}

// SessionExtendedEvent 会话延长事件
type SessionExtendedEvent struct {
	*BaseDomainEvent
	SessionID    string    `json:"session_id"`
	UserID       string    `json:"user_id"`
	NewExpiresAt time.Time `json:"new_expires_at"`
}

// NewSessionExtendedEvent 创建会话延长事件
func NewSessionExtendedEvent(sessionID, userID string, newExpiresAt time.Time) *SessionExtendedEvent {
	return &SessionExtendedEvent{
		BaseDomainEvent: NewBaseDomainEvent("session.extended", sessionID, "Session", 1),
		SessionID:       sessionID,
		UserID:          userID,
		NewExpiresAt:    newExpiresAt,
	}
}
