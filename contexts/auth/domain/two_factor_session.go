package domain

import (
	"time"

	"moeserver/shared/domain"
)

// TwoFactorSessionStatus 双因子认证会话状态
type TwoFactorSessionStatus string

const (
	// TwoFactorSessionStatusPending 等待TOTP验证
	TwoFactorSessionStatusPending TwoFactorSessionStatus = "pending"
	// TwoFactorSessionStatusCompleted 双因子认证完成
	TwoFactorSessionStatusCompleted TwoFactorSessionStatus = "completed"
	// TwoFactorSessionStatusExpired 会话已过期
	TwoFactorSessionStatusExpired TwoFactorSessionStatus = "expired"
	// TwoFactorSessionStatusCancelled 会话已取消
	TwoFactorSessionStatusCancelled TwoFactorSessionStatus = "cancelled"
)

// TwoFactorSession 双因子认证会话聚合根
type TwoFactorSession struct {
	*domain.BaseAggregateRoot
	sessionID      string
	userID         string
	username       string
	email          string
	roles          []string
	permissions    []string
	isActive       bool
	status         TwoFactorSessionStatus
	clientInfo     *ClientInfo
	expiresAt      time.Time
	completedAt    *time.Time
	totpRequired   bool
	totpCompleted  bool
}

// NewTwoFactorSession 创建新的双因子认证会话
func NewTwoFactorSession(
	sessionID, userID, username, email string,
	roles, permissions []string,
	isActive bool,
	clientInfo *ClientInfo,
	totpRequired bool,
	expirationDuration time.Duration,
) (*TwoFactorSession, error) {
	if sessionID == "" {
		return nil, domain.NewValidationError("session ID is required")
	}

	if userID == "" {
		return nil, domain.NewValidationError("user ID is required")
	}

	if username == "" {
		return nil, domain.NewValidationError("username is required")
	}

	if email == "" {
		return nil, domain.NewValidationError("email is required")
	}

	if expirationDuration <= 0 {
		return nil, domain.NewValidationError("expiration duration must be positive")
	}

	expiresAt := time.Now().Add(expirationDuration)

	session := &TwoFactorSession{
		BaseAggregateRoot: domain.NewBaseAggregateRoot(),
		sessionID:         sessionID,
		userID:            userID,
		username:          username,
		email:             email,
		roles:             roles,
		permissions:       permissions,
		isActive:          isActive,
		status:            TwoFactorSessionStatusPending,
		clientInfo:        clientInfo,
		expiresAt:         expiresAt,
		totpRequired:      totpRequired,
		totpCompleted:     false,
	}

	// 发布双因子认证会话创建事件
	session.AddDomainEvent(NewTwoFactorSessionCreatedEvent(sessionID, userID, totpRequired))

	return session, nil
}

// SessionID 获取会话ID
func (s *TwoFactorSession) SessionID() string {
	return s.sessionID
}

// UserID 获取用户ID
func (s *TwoFactorSession) UserID() string {
	return s.userID
}

// Username 获取用户名
func (s *TwoFactorSession) Username() string {
	return s.username
}

// Email 获取邮箱
func (s *TwoFactorSession) Email() string {
	return s.email
}

// Roles 获取角色列表
func (s *TwoFactorSession) Roles() []string {
	return s.roles
}

// Permissions 获取权限列表
func (s *TwoFactorSession) Permissions() []string {
	return s.permissions
}

// IsActive 获取用户激活状态
func (s *TwoFactorSession) IsActive() bool {
	return s.isActive
}

// Status 获取会话状态
func (s *TwoFactorSession) Status() TwoFactorSessionStatus {
	return s.status
}

// ClientInfo 获取客户端信息
func (s *TwoFactorSession) ClientInfo() *ClientInfo {
	return s.clientInfo
}

// ExpiresAt 获取过期时间
func (s *TwoFactorSession) ExpiresAt() time.Time {
	return s.expiresAt
}

// CompletedAt 获取完成时间
func (s *TwoFactorSession) CompletedAt() *time.Time {
	return s.completedAt
}

// TOTPRequired 检查是否需要TOTP验证
func (s *TwoFactorSession) TOTPRequired() bool {
	return s.totpRequired
}

// TOTPCompleted 检查TOTP是否已完成
func (s *TwoFactorSession) TOTPCompleted() bool {
	return s.totpCompleted
}

// IsExpired 检查会话是否过期
func (s *TwoFactorSession) IsExpired() bool {
	return time.Now().After(s.expiresAt)
}

// IsValid 检查会话是否有效
func (s *TwoFactorSession) IsValid() bool {
	return s.status == TwoFactorSessionStatusPending && !s.IsExpired()
}

// IsCompleted 检查双因子认证是否完成
func (s *TwoFactorSession) IsCompleted() bool {
	return s.status == TwoFactorSessionStatusCompleted
}

// CompleteTOTPVerification 完成TOTP验证
func (s *TwoFactorSession) CompleteTOTPVerification() error {
	if !s.IsValid() {
		return domain.NewInvalidStateError("cannot complete TOTP verification on invalid session")
	}

	if !s.totpRequired {
		return domain.NewBusinessRuleError("TOTP verification not required for this session")
	}

	if s.totpCompleted {
		return domain.NewBusinessRuleError("TOTP verification already completed")
	}

	s.totpCompleted = true

	// 检查是否所有必需的验证都已完成
	if s.isAllVerificationCompleted() {
		s.completeTwoFactorAuth()
	}

	// 发布TOTP验证完成事件
	s.AddDomainEvent(NewTwoFactorTOTPCompletedEvent(s.sessionID, s.userID))

	return nil
}

// CompleteTwoFactorAuth 完成双因子认证
func (s *TwoFactorSession) completeTwoFactorAuth() {
	now := time.Now()
	s.status = TwoFactorSessionStatusCompleted
	s.completedAt = &now

	// 发布双因子认证完成事件
	s.AddDomainEvent(NewTwoFactorAuthCompletedEvent(s.sessionID, s.userID))
}

// isAllVerificationCompleted 检查所有必需的验证是否都已完成
func (s *TwoFactorSession) isAllVerificationCompleted() bool {
	// 如果需要TOTP验证，检查是否已完成
	if s.totpRequired && !s.totpCompleted {
		return false
	}

	// 可以在这里添加其他验证类型的检查
	// 例如：SMS验证、邮件验证等

	return true
}

// Cancel 取消双因子认证会话
func (s *TwoFactorSession) Cancel() error {
	if s.status == TwoFactorSessionStatusCompleted {
		return domain.NewBusinessRuleError("cannot cancel completed session")
	}

	if s.status == TwoFactorSessionStatusCancelled {
		return domain.NewBusinessRuleError("session is already cancelled")
	}

	s.status = TwoFactorSessionStatusCancelled

	// 发布会话取消事件
	s.AddDomainEvent(NewTwoFactorSessionCancelledEvent(s.sessionID, s.userID))

	return nil
}

// MarkExpired 标记会话为过期
func (s *TwoFactorSession) MarkExpired() error {
	if s.status == TwoFactorSessionStatusCompleted {
		return domain.NewBusinessRuleError("cannot expire completed session")
	}

	if s.status == TwoFactorSessionStatusExpired {
		return domain.NewBusinessRuleError("session is already expired")
	}

	s.status = TwoFactorSessionStatusExpired

	// 发布会话过期事件
	s.AddDomainEvent(NewTwoFactorSessionExpiredEvent(s.sessionID, s.userID))

	return nil
}

// ExtendExpiration 延长会话过期时间
func (s *TwoFactorSession) ExtendExpiration(newExpiresAt time.Time) error {
	if newExpiresAt.Before(time.Now()) {
		return domain.NewValidationError("expiration time must be in the future")
	}

	if !s.IsValid() {
		return domain.NewInvalidStateError("cannot extend invalid session")
	}

	s.expiresAt = newExpiresAt

	// 发布会话延长事件
	s.AddDomainEvent(NewTwoFactorSessionExtendedEvent(s.sessionID, s.userID, newExpiresAt))

	return nil
}

// UpdateClientInfo 更新客户端信息
func (s *TwoFactorSession) UpdateClientInfo(clientInfo *ClientInfo) {
	s.clientInfo = clientInfo
}

// ReconstructTwoFactorSession 重建双因子认证会话对象（从数据库加载时使用，不触发领域事件）
func ReconstructTwoFactorSession(
	id, sessionID, userID, username, email string,
	roles, permissions []string,
	isActive bool,
	status TwoFactorSessionStatus,
	clientInfo *ClientInfo,
	expiresAt time.Time,
	completedAt *time.Time,
	totpRequired, totpCompleted bool,
) *TwoFactorSession {
	return &TwoFactorSession{
		BaseAggregateRoot: domain.NewBaseAggregateRootWithID(id),
		sessionID:         sessionID,
		userID:            userID,
		username:          username,
		email:             email,
		roles:             roles,
		permissions:       permissions,
		isActive:          isActive,
		status:            status,
		clientInfo:        clientInfo,
		expiresAt:         expiresAt,
		completedAt:       completedAt,
		totpRequired:      totpRequired,
		totpCompleted:     totpCompleted,
	}
}