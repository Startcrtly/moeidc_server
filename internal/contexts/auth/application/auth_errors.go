// Package application contains the auth context application layer
package application

import (
	"net/http"
	"strings"

	"moeserver/shared/domain"

	"github.com/gin-gonic/gin"
)

// ErrorResponse 标准化错误响应格式
type ErrorResponse struct {
	Error   string      `json:"error"`
	Code    string      `json:"code"`
	Message string      `json:"message"`
	Details interface{} `json:"details,omitempty"`
	TraceID string      `json:"trace_id,omitempty"`
}

// AuthErrorCode 认证错误代码常量
const (
	// Authentication errors
	ErrCodeInvalidToken       = "INVALID_TOKEN"
	ErrCodeExpiredToken       = "EXPIRED_TOKEN"
	ErrCodeMissingToken       = "MISSING_TOKEN"
	ErrCodeInvalidCredentials = "INVALID_CREDENTIALS"
	ErrCodeAccountLocked      = "ACCOUNT_LOCKED"
	ErrCodeAccountDisabled    = "ACCOUNT_DISABLED"

	// Authorization errors
	ErrCodeInsufficientPermissions = "INSUFFICIENT_PERMISSIONS"
	ErrCodeTwoFactorRequired       = "TWO_FACTOR_REQUIRED"
	ErrCodeTwoFactorInvalid        = "TWO_FACTOR_INVALID"

	// Session errors
	ErrCodeSessionExpired  = "SESSION_EXPIRED"
	ErrCodeSessionInvalid  = "SESSION_INVALID"
	ErrCodeSessionNotFound = "SESSION_NOT_FOUND"

	// TOTP errors
	ErrCodeTOTPNotSetup      = "TOTP_NOT_SETUP"
	ErrCodeTOTPAlreadySetup  = "TOTP_ALREADY_SETUP"
	ErrCodeTOTPInvalidCode   = "TOTP_INVALID_CODE"
	ErrCodeTOTPSetupRequired = "TOTP_SETUP_REQUIRED"

	// Rate limiting errors
	ErrCodeRateLimitExceeded = "RATE_LIMIT_EXCEEDED"
	ErrCodeTooManyAttempts   = "TOO_MANY_ATTEMPTS"

	// Generic errors
	ErrCodeInternalError = "INTERNAL_ERROR"
	ErrCodeBadRequest    = "BAD_REQUEST"
)

// SecuritySafeMessages 安全的错误消息映射
var SecuritySafeMessages = map[string]string{
	ErrCodeInvalidToken:            "Authentication token is invalid",
	ErrCodeExpiredToken:            "Authentication token has expired",
	ErrCodeMissingToken:            "Authentication token is required",
	ErrCodeInvalidCredentials:      "Invalid username or password",
	ErrCodeAccountLocked:           "Account is temporarily locked",
	ErrCodeAccountDisabled:         "Account is disabled",
	ErrCodeInsufficientPermissions: "Insufficient permissions to access this resource",
	ErrCodeTwoFactorRequired:       "Two-factor authentication is required",
	ErrCodeTwoFactorInvalid:        "Invalid two-factor authentication code",
	ErrCodeSessionExpired:          "Session has expired",
	ErrCodeSessionInvalid:          "Session is invalid",
	ErrCodeSessionNotFound:         "Session not found",
	ErrCodeTOTPNotSetup:            "TOTP is not set up for this account",
	ErrCodeTOTPAlreadySetup:        "TOTP is already set up for this account",
	ErrCodeTOTPInvalidCode:         "Invalid TOTP verification code",
	ErrCodeTOTPSetupRequired:       "TOTP setup is required",
	ErrCodeRateLimitExceeded:       "Rate limit exceeded, please try again later",
	ErrCodeTooManyAttempts:         "Too many failed attempts, please try again later",
	ErrCodeInternalError:           "An internal error occurred",
	ErrCodeBadRequest:              "Invalid request format",
}

// HandleAuthError 处理认证错误并返回适当的HTTP响应
func HandleAuthError(c *gin.Context, err error) {
	statusCode, response := MapDomainErrorToHTTP(err)

	// 添加请求追踪ID（如果存在）
	if traceID := c.GetString("trace_id"); traceID != "" {
		response["trace_id"] = traceID
	}

	c.JSON(statusCode, response)
}

// NewAuthErrorResponse 创建标准化的认证错误响应
func NewAuthErrorResponse(code string, message string, details interface{}) gin.H {
	response := gin.H{
		"error":   "Authentication Error",
		"code":    code,
		"message": message,
	}

	if details != nil {
		response["details"] = details
	}

	return response
}

// MapDomainErrorToHTTP 将领域错误映射到HTTP状态码和响应
func MapDomainErrorToHTTP(err error) (int, gin.H) {
	if err == nil {
		return http.StatusOK, gin.H{"message": "success"}
	}

	// 处理领域错误类型
	switch domainErr := err.(type) {
	case *domain.ValidationErrorType:
		return mapValidationError(domainErr)
	case *domain.NotFoundErrorType:
		return mapNotFoundError(domainErr)
	case *domain.UnauthorizedErrorType:
		return mapUnauthorizedError(domainErr)
	case *domain.ForbiddenErrorType:
		return mapForbiddenError(domainErr)
	case *domain.BusinessRuleErrorType:
		return mapBusinessRuleError(domainErr)
	case *domain.InvalidStateErrorType:
		return mapInvalidStateError(domainErr)
	case *domain.AlreadyExistsErrorType:
		return mapAlreadyExistsError(domainErr)
	case *domain.ConcurrencyErrorType:
		return mapConcurrencyError(domainErr)
	case *domain.InfrastructureErrorType:
		return mapInfrastructureError(domainErr)
	default:
		// 处理未知错误类型
		return mapGenericError(err)
	}
}

// mapValidationError 映射验证错误
func mapValidationError(err *domain.ValidationErrorType) (int, gin.H) {
	code := ErrCodeBadRequest
	message := getSecureSafeMessage(code, err.Message())

	return http.StatusBadRequest, NewAuthErrorResponse(code, message, err.Details())
}

// mapNotFoundError 映射未找到错误
func mapNotFoundError(err *domain.NotFoundErrorType) (int, gin.H) {
	// 根据错误消息确定具体的错误代码
	var code string
	switch {
	case containsKeyword(err.Message(), "session"):
		code = ErrCodeSessionNotFound
	case containsKeyword(err.Message(), "user"):
		code = ErrCodeInvalidCredentials // 不暴露用户是否存在
	default:
		code = ErrCodeInternalError
	}

	message := getSecureSafeMessage(code, err.Message())
	return http.StatusNotFound, NewAuthErrorResponse(code, message, nil)
}

// mapUnauthorizedError 映射未授权错误
func mapUnauthorizedError(err *domain.UnauthorizedErrorType) (int, gin.H) {
	var code string
	switch {
	case containsKeyword(err.Message(), "token"):
		if containsKeyword(err.Message(), "expired") {
			code = ErrCodeExpiredToken
		} else if containsKeyword(err.Message(), "invalid") {
			code = ErrCodeInvalidToken
		} else {
			code = ErrCodeMissingToken
		}
	case containsKeyword(err.Message(), "credentials"):
		code = ErrCodeInvalidCredentials
	case containsKeyword(err.Message(), "session"):
		code = ErrCodeSessionExpired
	default:
		code = ErrCodeInvalidToken
	}

	message := getSecureSafeMessage(code, err.Message())
	return http.StatusUnauthorized, NewAuthErrorResponse(code, message, nil)
}

// mapForbiddenError 映射禁止访问错误
func mapForbiddenError(err *domain.ForbiddenErrorType) (int, gin.H) {
	var code string
	switch {
	case containsKeyword(err.Message(), "permission"):
		code = ErrCodeInsufficientPermissions
	case containsKeyword(err.Message(), "two-factor") || containsKeyword(err.Message(), "2fa"):
		code = ErrCodeTwoFactorRequired
	case containsKeyword(err.Message(), "disabled"):
		code = ErrCodeAccountDisabled
	case containsKeyword(err.Message(), "locked"):
		code = ErrCodeAccountLocked
	default:
		code = ErrCodeInsufficientPermissions
	}

	message := getSecureSafeMessage(code, err.Message())
	return http.StatusForbidden, NewAuthErrorResponse(code, message, nil)
}

// mapBusinessRuleError 映射业务规则错误
func mapBusinessRuleError(err *domain.BusinessRuleErrorType) (int, gin.H) {
	var code string
	var statusCode int

	switch {
	case containsKeyword(err.Message(), "totp"):
		if containsKeyword(err.Message(), "already") {
			code = ErrCodeTOTPAlreadySetup
			statusCode = http.StatusConflict
		} else if containsKeyword(err.Message(), "not setup") {
			code = ErrCodeTOTPNotSetup
			statusCode = http.StatusBadRequest
		} else if containsKeyword(err.Message(), "invalid") {
			code = ErrCodeTOTPInvalidCode
			statusCode = http.StatusBadRequest
		} else {
			code = ErrCodeTOTPSetupRequired
			statusCode = http.StatusBadRequest
		}
	case containsKeyword(err.Message(), "rate limit"):
		code = ErrCodeRateLimitExceeded
		statusCode = http.StatusTooManyRequests
	case containsKeyword(err.Message(), "attempts"):
		code = ErrCodeTooManyAttempts
		statusCode = http.StatusTooManyRequests
	default:
		code = ErrCodeBadRequest
		statusCode = http.StatusBadRequest
	}

	message := getSecureSafeMessage(code, err.Message())
	return statusCode, NewAuthErrorResponse(code, message, err.Details())
}

// mapInvalidStateError 映射无效状态错误
func mapInvalidStateError(err *domain.InvalidStateErrorType) (int, gin.H) {
	var code string
	switch {
	case containsKeyword(err.Message(), "session"):
		code = ErrCodeSessionInvalid
	case containsKeyword(err.Message(), "token"):
		code = ErrCodeInvalidToken
	default:
		code = ErrCodeBadRequest
	}

	message := getSecureSafeMessage(code, err.Message())
	return http.StatusBadRequest, NewAuthErrorResponse(code, message, err.Details())
}

// mapAlreadyExistsError 映射已存在错误
func mapAlreadyExistsError(err *domain.AlreadyExistsErrorType) (int, gin.H) {
	var code string
	switch {
	case containsKeyword(err.Message(), "totp"):
		code = ErrCodeTOTPAlreadySetup
	default:
		code = ErrCodeBadRequest
	}

	message := getSecureSafeMessage(code, err.Message())
	return http.StatusConflict, NewAuthErrorResponse(code, message, err.Details())
}

// mapConcurrencyError 映射并发错误
func mapConcurrencyError(err *domain.ConcurrencyErrorType) (int, gin.H) {
	code := ErrCodeInternalError
	message := getSecureSafeMessage(code, "A conflict occurred, please try again")

	return http.StatusConflict, NewAuthErrorResponse(code, message, nil)
}

// mapInfrastructureError 映射基础设施错误
func mapInfrastructureError(err *domain.InfrastructureErrorType) (int, gin.H) {
	code := ErrCodeInternalError
	message := getSecureSafeMessage(code, err.Message())

	return http.StatusInternalServerError, NewAuthErrorResponse(code, message, nil)
}

// mapGenericError 映射通用错误
func mapGenericError(err error) (int, gin.H) {
	code := ErrCodeInternalError
	message := getSecureSafeMessage(code, err.Error())

	return http.StatusInternalServerError, NewAuthErrorResponse(code, message, nil)
}

// getSecureSafeMessage 获取安全的错误消息
func getSecureSafeMessage(code, originalMessage string) string {
	if safeMessage, exists := SecuritySafeMessages[code]; exists {
		return safeMessage
	}

	// 如果没有预定义的安全消息，返回通用消息
	return SecuritySafeMessages[ErrCodeInternalError]
}

// containsKeyword 检查消息是否包含关键词（不区分大小写）
func containsKeyword(message, keyword string) bool {
	if len(message) == 0 || len(keyword) == 0 {
		return false
	}
	return strings.Contains(strings.ToLower(message), strings.ToLower(keyword))
}
