package domain

import (
	"time"
)

// Session 会话聚合根
type Session struct {
	*BaseAggregateRoot
	sessionID    string
	userID       string
	jwtToken     string
	refreshToken string
	expiresAt    time.Time
	isActive     bool
	clientInfo   *ClientInfo
}

// ClientInfo 客户端信息
type ClientInfo struct {
	IPAddress string `json:"ip_address"`
	UserAgent string `json:"user_agent"`
	DeviceID  string `json:"device_id,omitempty"`
}

// NewSession 创建新会话
func NewSession(sessionID, userID, jwtToken, refreshToken string, expiresAt time.Time, clientInfo *ClientInfo) (*Session, error) {
	if sessionID == "" {
		return nil, NewValidationError("session ID is required")
	}

	if userID == "" {
		return nil, NewValidationError("user ID is required")
	}

	if jwtToken == "" {
		return nil, NewValidationError("JWT token is required")
	}

	if expiresAt.Before(time.Now()) {
		return nil, NewValidationError("expiration time must be in the future")
	}

	session := &Session{
		BaseAggregateRoot: NewBaseAggregateRoot(),
		sessionID:         sessionID,
		userID:            userID,
		jwtToken:          jwtToken,
		refreshToken:      refreshToken,
		expiresAt:         expiresAt,
		isActive:          true,
		clientInfo:        clientInfo,
	}

	// 发布会话创建事件
	session.AddDomainEvent(NewSessionCreatedEvent(sessionID, userID))

	return session, nil
}

// SessionID 获取会话ID
func (s *Session) SessionID() string {
	return s.sessionID
}

// UserID 获取用户ID
func (s *Session) UserID() string {
	return s.userID
}

// JWTToken 获取JWT令牌
func (s *Session) JWTToken() string {
	return s.jwtToken
}

// RefreshToken 获取刷新令牌
func (s *Session) RefreshToken() string {
	return s.refreshToken
}

// ExpiresAt 获取过期时间
func (s *Session) ExpiresAt() time.Time {
	return s.expiresAt
}

// IsActive 检查会话是否激活
func (s *Session) IsActive() bool {
	return s.isActive
}

// ClientInfo 获取客户端信息
func (s *Session) ClientInfo() *ClientInfo {
	return s.clientInfo
}

// IsExpired 检查会话是否过期
func (s *Session) IsExpired() bool {
	return time.Now().After(s.expiresAt)
}

// IsValid 检查会话是否有效
func (s *Session) IsValid() bool {
	return s.isActive && !s.IsExpired()
}

// RefreshJWTToken 刷新JWT令牌
func (s *Session) RefreshJWTToken(newJWTToken string, newExpiresAt time.Time) error {
	if newJWTToken == "" {
		return NewValidationError("JWT token is required")
	}

	if newExpiresAt.Before(time.Now()) {
		return NewValidationError("expiration time must be in the future")
	}

	if !s.IsValid() {
		return NewInvalidStateError("cannot refresh invalid session")
	}

	oldToken := s.jwtToken
	s.jwtToken = newJWTToken
	s.expiresAt = newExpiresAt

	s.AddDomainEvent(NewSessionRefreshedEvent(s.sessionID, s.userID, oldToken, newJWTToken))

	return nil
}

// Invalidate 使会话失效
func (s *Session) Invalidate() error {
	if !s.isActive {
		return NewBusinessRuleError("session is already inactive")
	}

	s.isActive = false
	s.AddDomainEvent(NewSessionInvalidatedEvent(s.sessionID, s.userID))

	return nil
}

// ExtendExpiration 延长会话过期时间
func (s *Session) ExtendExpiration(newExpiresAt time.Time) error {
	if newExpiresAt.Before(time.Now()) {
		return NewValidationError("expiration time must be in the future")
	}

	if !s.IsValid() {
		return NewInvalidStateError("cannot extend invalid session")
	}

	s.expiresAt = newExpiresAt
	s.AddDomainEvent(NewSessionExtendedEvent(s.sessionID, s.userID, newExpiresAt))

	return nil
}

// UpdateClientInfo 更新客户端信息
func (s *Session) UpdateClientInfo(clientInfo *ClientInfo) {
	s.clientInfo = clientInfo
}

// ReconstructSession 重建会话对象（从数据库加载时使用，不触发领域事件）
func ReconstructSession(
	id, sessionID, userID, jwtToken, refreshToken string,
	expiresAt time.Time,
	isActive bool,
	clientInfo *ClientInfo,
) *Session {
	return &Session{
		BaseAggregateRoot: NewBaseAggregateRootWithID(id),
		sessionID:         sessionID,
		userID:            userID,
		jwtToken:          jwtToken,
		refreshToken:      refreshToken,
		expiresAt:         expiresAt,
		isActive:          isActive,
		clientInfo:        clientInfo,
	}
}

// SessionRepository 会话仓储接口
type SessionRepository interface {
	Repository[*Session]
	FindBySessionID(sessionID string) (*Session, error)
	FindByUserID(userID string) ([]*Session, error)
	FindActiveByUserID(userID string) ([]*Session, error)
	DeleteExpiredSessions() error
	DeleteByUserID(userID string) error
}
