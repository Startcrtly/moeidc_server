package totp

import (
	"errors"
	"fmt"
)

// TOTP相关错误定义
var (
	// 基础错误
	ErrTOTPNotEnabled        = errors.New("TOTP not enabled for user")
	ErrTOTPAlreadyEnabled    = errors.New("TOTP already enabled for user")
	ErrTOTPSecretNotFound    = errors.New("TOTP secret not found")
	ErrInvalidTOTPSecret     = errors.New("invalid TOTP secret")
	
	// 验证码错误
	ErrInvalidTOTPCode       = errors.New("invalid TOTP code")
	ErrTOTPCodeExpired       = errors.New("TOTP code expired")
	ErrTOTPCodeReused        = errors.New("TOTP code already used")
	ErrTOTPCodeTooWeak       = errors.New("TOTP code is too weak")
	
	// 恢复代码错误
	ErrInvalidRecoveryCode   = errors.New("invalid recovery code")
	ErrRecoveryCodeUsed      = errors.New("recovery code already used")
	ErrRecoveryCodeNotFound  = errors.New("recovery code not found")
	ErrRecoveryCodesExhausted = errors.New("all recovery codes have been used")
	
	// 安全和限制错误
	ErrTOTPRateLimitExceeded = errors.New("TOTP validation rate limit exceeded")
	ErrAccountLocked         = errors.New("account temporarily locked due to too many failed attempts")
	ErrTOTPSetupRequired     = errors.New("TOTP setup is required for this account")
	
	// 配置和系统错误
	ErrInvalidTOTPConfig     = errors.New("invalid TOTP configuration")
	ErrEncryptionFailed      = errors.New("failed to encrypt TOTP secret")
	ErrDecryptionFailed      = errors.New("failed to decrypt TOTP secret")
	ErrQRCodeGenerationFailed = errors.New("failed to generate QR code")
	
	// 数据库和缓存错误
	ErrTOTPDatabaseError     = errors.New("TOTP database operation failed")
	ErrTOTPCacheError        = errors.New("TOTP cache operation failed")
)

// TOTPError TOTP错误类型
type TOTPError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Cause   error  `json:"-"`
}

// Error 实现error接口
func (e *TOTPError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

// Unwrap 支持errors.Unwrap
func (e *TOTPError) Unwrap() error {
	return e.Cause
}

// Is 支持errors.Is
func (e *TOTPError) Is(target error) bool {
	if t, ok := target.(*TOTPError); ok {
		return e.Code == t.Code
	}
	return false
}

// TOTP错误代码常量
const (
	ErrCodeTOTPNotEnabled        = "TOTP_NOT_ENABLED"
	ErrCodeTOTPAlreadyEnabled    = "TOTP_ALREADY_ENABLED"
	ErrCodeInvalidTOTPCode       = "INVALID_TOTP_CODE"
	ErrCodeTOTPCodeExpired       = "TOTP_CODE_EXPIRED"
	ErrCodeTOTPCodeReused        = "TOTP_CODE_REUSED"
	ErrCodeInvalidRecoveryCode   = "INVALID_RECOVERY_CODE"
	ErrCodeRecoveryCodeUsed      = "RECOVERY_CODE_USED"
	ErrCodeRateLimitExceeded     = "RATE_LIMIT_EXCEEDED"
	ErrCodeAccountLocked         = "ACCOUNT_LOCKED"
	ErrCodeTOTPSetupRequired     = "TOTP_SETUP_REQUIRED"
	ErrCodeInvalidConfig         = "INVALID_CONFIG"
	ErrCodeEncryptionFailed      = "ENCRYPTION_FAILED"
	ErrCodeDecryptionFailed      = "DECRYPTION_FAILED"
	ErrCodeQRCodeFailed          = "QR_CODE_FAILED"
	ErrCodeDatabaseError         = "DATABASE_ERROR"
	ErrCodeCacheError            = "CACHE_ERROR"
)

// NewTOTPError 创建TOTP错误
func NewTOTPError(code, message string, cause error) *TOTPError {
	return &TOTPError{
		Code:    code,
		Message: message,
		Cause:   cause,
	}
}

// 预定义的TOTP错误实例
var (
	ErrTOTPNotEnabledError = &TOTPError{
		Code:    ErrCodeTOTPNotEnabled,
		Message: "TOTP is not enabled for this user",
	}
	
	ErrTOTPAlreadyEnabledError = &TOTPError{
		Code:    ErrCodeTOTPAlreadyEnabled,
		Message: "TOTP is already enabled for this user",
	}
	
	ErrInvalidTOTPCodeError = &TOTPError{
		Code:    ErrCodeInvalidTOTPCode,
		Message: "The provided TOTP code is invalid",
	}
	
	ErrTOTPCodeExpiredError = &TOTPError{
		Code:    ErrCodeTOTPCodeExpired,
		Message: "The TOTP code has expired",
	}
	
	ErrTOTPCodeReusedError = &TOTPError{
		Code:    ErrCodeTOTPCodeReused,
		Message: "The TOTP code has already been used",
	}
	
	ErrInvalidRecoveryCodeError = &TOTPError{
		Code:    ErrCodeInvalidRecoveryCode,
		Message: "The provided recovery code is invalid",
	}
	
	ErrRecoveryCodeUsedError = &TOTPError{
		Code:    ErrCodeRecoveryCodeUsed,
		Message: "The recovery code has already been used",
	}
	
	ErrRateLimitExceededError = &TOTPError{
		Code:    ErrCodeRateLimitExceeded,
		Message: "Too many TOTP validation attempts, please try again later",
	}
	
	ErrAccountLockedError = &TOTPError{
		Code:    ErrCodeAccountLocked,
		Message: "Account is temporarily locked due to too many failed attempts",
	}
	
	ErrTOTPSetupRequiredError = &TOTPError{
		Code:    ErrCodeTOTPSetupRequired,
		Message: "TOTP setup is required for this account",
	}
)

// WrapTOTPError 包装错误为TOTP错误
func WrapTOTPError(code, message string, cause error) error {
	return NewTOTPError(code, message, cause)
}

// IsTOTPError 检查是否为TOTP错误
func IsTOTPError(err error) bool {
	_, ok := err.(*TOTPError)
	return ok
}

// GetTOTPErrorCode 获取TOTP错误代码
func GetTOTPErrorCode(err error) string {
	if totpErr, ok := err.(*TOTPError); ok {
		return totpErr.Code
	}
	return ""
}

// IsTemporaryError 检查是否为临时错误
func IsTemporaryError(err error) bool {
	if totpErr, ok := err.(*TOTPError); ok {
		switch totpErr.Code {
		case ErrCodeRateLimitExceeded, ErrCodeAccountLocked, ErrCodeCacheError:
			return true
		}
	}
	return false
}

// IsSecurityError 检查是否为安全相关错误
func IsSecurityError(err error) bool {
	if totpErr, ok := err.(*TOTPError); ok {
		switch totpErr.Code {
		case ErrCodeInvalidTOTPCode, ErrCodeTOTPCodeReused, ErrCodeInvalidRecoveryCode,
			 ErrCodeRecoveryCodeUsed, ErrCodeRateLimitExceeded, ErrCodeAccountLocked:
			return true
		}
	}
	return false
}

// IsConfigurationError 检查是否为配置错误
func IsConfigurationError(err error) bool {
	if totpErr, ok := err.(*TOTPError); ok {
		switch totpErr.Code {
		case ErrCodeInvalidConfig, ErrCodeEncryptionFailed, ErrCodeDecryptionFailed:
			return true
		}
	}
	return false
}

// ErrorResponse HTTP错误响应结构
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ToErrorResponse 将TOTP错误转换为HTTP错误响应
func ToErrorResponse(err error) *ErrorResponse {
	if totpErr, ok := err.(*TOTPError); ok {
		return &ErrorResponse{
			Error:   "totp_error",
			Code:    totpErr.Code,
			Message: totpErr.Message,
		}
	}
	
	return &ErrorResponse{
		Error:   "internal_error",
		Code:    "INTERNAL_ERROR",
		Message: "An internal error occurred",
	}
}