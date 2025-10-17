package application

import (
	"errors"
	"fmt"
)

// Application layer errors
var (
	// 认证提交相关错误
	ErrVerificationAlreadyExists = errors.New("verification already exists for this user")
	ErrDuplicateIDNumber         = errors.New("ID number already registered by another user")
	ErrInvalidRealName           = errors.New("invalid real name format")
	ErrInvalidIDNumber           = errors.New("invalid ID number format")
	ErrEncryptionFailed          = errors.New("failed to encrypt verification data")

	// 认证审核相关错误
	ErrVerificationNotFound   = errors.New("verification not found")
	ErrVerificationNotPending = errors.New("verification is not in pending status")
	ErrInvalidVerifierID      = errors.New("invalid verifier ID")
	ErrInvalidAction          = errors.New("invalid verification action")
	ErrMissingRejectionReason = errors.New("rejection reason is required when rejecting")

	// 状态查询相关错误
	ErrUserNotFound     = errors.New("user not found")
	ErrCacheUnavailable = errors.New("cache service unavailable")

	// 批量操作相关错误
	ErrEmptyVerificationList = errors.New("verification list cannot be empty")
	ErrTooManyVerifications  = errors.New("too many verifications in batch operation")
	ErrPartialBatchFailure   = errors.New("some verifications failed in batch operation")
)

// ApplicationError 应用层错误
type ApplicationError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
	Cause   error  `json:"-"`
}

// Error 实现error接口
func (e *ApplicationError) Error() string {
	if e.Details != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Details)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap 支持errors.Unwrap
func (e *ApplicationError) Unwrap() error {
	return e.Cause
}

// NewApplicationError 创建应用层错误
func NewApplicationError(code, message string, cause error) *ApplicationError {
	return &ApplicationError{
		Code:    code,
		Message: message,
		Cause:   cause,
	}
}

// NewValidationError 创建验证错误
func NewValidationError(message string, details string) *ApplicationError {
	return &ApplicationError{
		Code:    "VALIDATION_ERROR",
		Message: message,
		Details: details,
	}
}

// NewBusinessRuleError 创建业务规则错误
func NewBusinessRuleError(message string, cause error) *ApplicationError {
	return &ApplicationError{
		Code:    "BUSINESS_RULE_ERROR",
		Message: message,
		Cause:   cause,
	}
}

// NewInfrastructureError 创建基础设施错误
func NewInfrastructureError(message string, cause error) *ApplicationError {
	return &ApplicationError{
		Code:    "INFRASTRUCTURE_ERROR",
		Message: message,
		Cause:   cause,
	}
}

// IsApplicationError 检查是否为应用层错误
func IsApplicationError(err error) bool {
	var appErr *ApplicationError
	return errors.As(err, &appErr)
}

// GetApplicationError 获取应用层错误
func GetApplicationError(err error) *ApplicationError {
	var appErr *ApplicationError
	if errors.As(err, &appErr) {
		return appErr
	}
	return nil
}
