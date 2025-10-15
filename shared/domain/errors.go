package domain

// DomainError 通用领域错误接口
type DomainError interface {
	error
	ErrorCode() string
	ErrorType() string
}

// ErrorType 错误类型
type ErrorType string

const (
	ValidationError   ErrorType = "VALIDATION_ERROR"
	BusinessRuleError ErrorType = "BUSINESS_RULE_ERROR"
	NotFoundError     ErrorType = "NOT_FOUND_ERROR"
	UnauthorizedError ErrorType = "UNAUTHORIZED_ERROR"
	ForbiddenError    ErrorType = "FORBIDDEN_ERROR"
	ConflictError     ErrorType = "CONFLICT_ERROR"
	InternalError     ErrorType = "INTERNAL_ERROR"
)