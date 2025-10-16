package domain

import (
	"time"

	"moeserver/shared/domain"
)

// TOTPEnabledEvent TOTP启用事件
type TOTPEnabledEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	ClientIP  string    `json:"client_ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// NewTOTPEnabledEvent 创建TOTP启用事件
func NewTOTPEnabledEvent(userID, clientIP, userAgent string) *TOTPEnabledEvent {
	return &TOTPEnabledEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.enabled", userID, "TOTP", 1),
		UserID:          userID,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		Timestamp:       time.Now(),
	}
}

// TOTPDisabledEvent TOTP禁用事件
type TOTPDisabledEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	ClientIP  string    `json:"client_ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// NewTOTPDisabledEvent 创建TOTP禁用事件
func NewTOTPDisabledEvent(userID, clientIP, userAgent string) *TOTPDisabledEvent {
	return &TOTPDisabledEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.disabled", userID, "TOTP", 1),
		UserID:          userID,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		Timestamp:       time.Now(),
	}
}

// TOTPValidationSuccessEvent TOTP验证成功事件
type TOTPValidationSuccessEvent struct {
	*domain.BaseDomainEvent
	UserID       string    `json:"user_id"`
	SessionID    string    `json:"session_id,omitempty"`
	ClientIP     string    `json:"client_ip,omitempty"`
	UserAgent    string    `json:"user_agent,omitempty"`
	CodeType     string    `json:"code_type"` // "totp_code" 或 "recovery_code"
	Timestamp    time.Time `json:"timestamp"`
}

// NewTOTPValidationSuccessEvent 创建TOTP验证成功事件
func NewTOTPValidationSuccessEvent(userID, sessionID, clientIP, userAgent, codeType string) *TOTPValidationSuccessEvent {
	return &TOTPValidationSuccessEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.validation_success", userID, "TOTP", 1),
		UserID:          userID,
		SessionID:       sessionID,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		CodeType:        codeType,
		Timestamp:       time.Now(),
	}
}

// TOTPValidationFailedEvent TOTP验证失败事件
type TOTPValidationFailedEvent struct {
	*domain.BaseDomainEvent
	UserID       string    `json:"user_id"`
	SessionID    string    `json:"session_id,omitempty"`
	ClientIP     string    `json:"client_ip,omitempty"`
	UserAgent    string    `json:"user_agent,omitempty"`
	CodeType     string    `json:"code_type"` // "totp_code" 或 "recovery_code"
	Reason       string    `json:"reason"`
	Timestamp    time.Time `json:"timestamp"`
}

// NewTOTPValidationFailedEvent 创建TOTP验证失败事件
func NewTOTPValidationFailedEvent(userID, sessionID, clientIP, userAgent, codeType, reason string) *TOTPValidationFailedEvent {
	return &TOTPValidationFailedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.validation_failed", userID, "TOTP", 1),
		UserID:          userID,
		SessionID:       sessionID,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		CodeType:        codeType,
		Reason:          reason,
		Timestamp:       time.Now(),
	}
}

// TOTPRecoveryCodesGeneratedEvent TOTP恢复代码生成事件
type TOTPRecoveryCodesGeneratedEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	Count     int       `json:"count"`
	ClientIP  string    `json:"client_ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// NewTOTPRecoveryCodesGeneratedEvent 创建TOTP恢复代码生成事件
func NewTOTPRecoveryCodesGeneratedEvent(userID string, count int, clientIP, userAgent string) *TOTPRecoveryCodesGeneratedEvent {
	return &TOTPRecoveryCodesGeneratedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.recovery_codes_generated", userID, "TOTP", 1),
		UserID:          userID,
		Count:           count,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		Timestamp:       time.Now(),
	}
}

// TOTPRecoveryCodeUsedEvent TOTP恢复代码使用事件
type TOTPRecoveryCodeUsedEvent struct {
	*domain.BaseDomainEvent
	UserID         string    `json:"user_id"`
	SessionID      string    `json:"session_id,omitempty"`
	ClientIP       string    `json:"client_ip,omitempty"`
	UserAgent      string    `json:"user_agent,omitempty"`
	RemainingCodes int       `json:"remaining_codes"`
	Timestamp      time.Time `json:"timestamp"`
}

// NewTOTPRecoveryCodeUsedEvent 创建TOTP恢复代码使用事件
func NewTOTPRecoveryCodeUsedEvent(userID, sessionID, clientIP, userAgent string, remainingCodes int) *TOTPRecoveryCodeUsedEvent {
	return &TOTPRecoveryCodeUsedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.recovery_code_used", userID, "TOTP", 1),
		UserID:          userID,
		SessionID:       sessionID,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		RemainingCodes:  remainingCodes,
		Timestamp:       time.Now(),
	}
}

// TOTPSuspiciousActivityEvent TOTP可疑活动事件
type TOTPSuspiciousActivityEvent struct {
	*domain.BaseDomainEvent
	UserID       string    `json:"user_id"`
	ActivityType string    `json:"activity_type"` // "rate_limit_exceeded", "multiple_failures", "unusual_location"
	ClientIP     string    `json:"client_ip,omitempty"`
	UserAgent    string    `json:"user_agent,omitempty"`
	Details      string    `json:"details,omitempty"`
	Timestamp    time.Time `json:"timestamp"`
}

// NewTOTPSuspiciousActivityEvent 创建TOTP可疑活动事件
func NewTOTPSuspiciousActivityEvent(userID, activityType, clientIP, userAgent, details string) *TOTPSuspiciousActivityEvent {
	return &TOTPSuspiciousActivityEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.suspicious_activity", userID, "TOTP", 1),
		UserID:          userID,
		ActivityType:    activityType,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		Details:         details,
		Timestamp:       time.Now(),
	}
}

// TOTPAccountLockedEvent TOTP账户锁定事件
type TOTPAccountLockedEvent struct {
	*domain.BaseDomainEvent
	UserID       string        `json:"user_id"`
	Reason       string        `json:"reason"`
	LockDuration time.Duration `json:"lock_duration"`
	ClientIP     string        `json:"client_ip,omitempty"`
	UserAgent    string        `json:"user_agent,omitempty"`
	Timestamp    time.Time     `json:"timestamp"`
}

// NewTOTPAccountLockedEvent 创建TOTP账户锁定事件
func NewTOTPAccountLockedEvent(userID, reason string, lockDuration time.Duration, clientIP, userAgent string) *TOTPAccountLockedEvent {
	return &TOTPAccountLockedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.account_locked", userID, "TOTP", 1),
		UserID:          userID,
		Reason:          reason,
		LockDuration:    lockDuration,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		Timestamp:       time.Now(),
	}
}

// TOTPAccountUnlockedEvent TOTP账户解锁事件
type TOTPAccountUnlockedEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	Reason    string    `json:"reason"`
	AdminID   string    `json:"admin_id,omitempty"`
	ClientIP  string    `json:"client_ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// NewTOTPAccountUnlockedEvent 创建TOTP账户解锁事件
func NewTOTPAccountUnlockedEvent(userID, reason, adminID, clientIP, userAgent string) *TOTPAccountUnlockedEvent {
	return &TOTPAccountUnlockedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.account_unlocked", userID, "TOTP", 1),
		UserID:          userID,
		Reason:          reason,
		AdminID:         adminID,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		Timestamp:       time.Now(),
	}
}

// TOTPSecretRegeneratedEvent TOTP密钥重新生成事件
type TOTPSecretRegeneratedEvent struct {
	*domain.BaseDomainEvent
	UserID    string    `json:"user_id"`
	AdminID   string    `json:"admin_id,omitempty"`
	Reason    string    `json:"reason"`
	ClientIP  string    `json:"client_ip,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// NewTOTPSecretRegeneratedEvent 创建TOTP密钥重新生成事件
func NewTOTPSecretRegeneratedEvent(userID, adminID, reason, clientIP, userAgent string) *TOTPSecretRegeneratedEvent {
	return &TOTPSecretRegeneratedEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.secret_regenerated", userID, "TOTP", 1),
		UserID:          userID,
		AdminID:         adminID,
		Reason:          reason,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		Timestamp:       time.Now(),
	}
}

// TOTPBackupCodesLowEvent TOTP备用代码不足事件
type TOTPBackupCodesLowEvent struct {
	*domain.BaseDomainEvent
	UserID         string    `json:"user_id"`
	RemainingCodes int       `json:"remaining_codes"`
	Threshold      int       `json:"threshold"`
	Timestamp      time.Time `json:"timestamp"`
}

// NewTOTPBackupCodesLowEvent 创建TOTP备用代码不足事件
func NewTOTPBackupCodesLowEvent(userID string, remainingCodes, threshold int) *TOTPBackupCodesLowEvent {
	return &TOTPBackupCodesLowEvent{
		BaseDomainEvent: domain.NewBaseDomainEvent("totp.backup_codes_low", userID, "TOTP", 1),
		UserID:          userID,
		RemainingCodes:  remainingCodes,
		Threshold:       threshold,
		Timestamp:       time.Now(),
	}
}