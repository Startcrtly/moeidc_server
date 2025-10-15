package domain

import "fmt"

// 错误代码常量
const (
	ErrCodeValidation     = "VALIDATION_ERROR"
	ErrCodeNotFound       = "NOT_FOUND"
	ErrCodeAlreadyExists  = "ALREADY_EXISTS"
	ErrCodeInvalidState   = "INVALID_STATE"
	ErrCodeBusinessRule   = "BUSINESS_RULE_VIOLATION"
	ErrCodeConcurrency    = "CONCURRENCY_ERROR"
	ErrCodeInfrastructure = "INFRASTRUCTURE_ERROR"
	ErrCodeUnauthorized   = "UNAUTHORIZED"
	ErrCodeForbidden      = "FORBIDDEN"
)

// DomainError 领域错误接口
type DomainError interface {
	error
	Code() string
	Message() string
	Details() map[string]interface{}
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

// BaseDomainError 基础领域错误
type BaseDomainError struct {
	code    string
	message string
	details map[string]interface{}
}

// NewDomainError 创建领域错误
func NewDomainError(code, message string) *BaseDomainError {
	return &BaseDomainError{
		code:    code,
		message: message,
		details: make(map[string]interface{}),
	}
}

// NewDomainErrorWithDetails 创建带详情的领域错误
func NewDomainErrorWithDetails(code, message string, details map[string]interface{}) *BaseDomainError {
	return &BaseDomainError{
		code:    code,
		message: message,
		details: details,
	}
}

// Error 实现error接口
func (e *BaseDomainError) Error() string {
	return e.message
}

// Code 获取错误代码
func (e *BaseDomainError) Code() string {
	return e.code
}

// Message 获取错误消息
func (e *BaseDomainError) Message() string {
	return e.message
}

// Details 获取错误详情
func (e *BaseDomainError) Details() map[string]interface{} {
	return e.details
}

// WithDetail 添加错误详情
func (e *BaseDomainError) WithDetail(key string, value interface{}) *BaseDomainError {
	e.details[key] = value
	return e
}

// 预定义的领域错误

// ValidationError 验证错误
type ValidationErrorType struct {
	*BaseDomainError
}

// NewValidationError 创建验证错误
func NewValidationError(message string) *ValidationErrorType {
	return &ValidationErrorType{
		BaseDomainError: NewDomainError(ErrCodeValidation, message),
	}
}

// NotFoundErrorType 未找到错误
type NotFoundErrorType struct {
	*BaseDomainError
}

// NewNotFoundError 创建未找到错误
func NewNotFoundError(resource string) *NotFoundErrorType {
	return &NotFoundErrorType{
		BaseDomainError: NewDomainError(ErrCodeNotFound, fmt.Sprintf("%s not found", resource)),
	}
}

// AlreadyExistsErrorType 已存在错误
type AlreadyExistsErrorType struct {
	*BaseDomainError
}

// NewAlreadyExistsError 创建已存在错误
func NewAlreadyExistsError(resource string) *AlreadyExistsErrorType {
	return &AlreadyExistsErrorType{
		BaseDomainError: NewDomainError(ErrCodeAlreadyExists, fmt.Sprintf("%s already exists", resource)),
	}
}

// InvalidStateErrorType 无效状态错误
type InvalidStateErrorType struct {
	*BaseDomainError
}

// NewInvalidStateError 创建无效状态错误
func NewInvalidStateError(message string) *InvalidStateErrorType {
	return &InvalidStateErrorType{
		BaseDomainError: NewDomainError(ErrCodeInvalidState, message),
	}
}

// BusinessRuleErrorType 业务规则错误
type BusinessRuleErrorType struct {
	*BaseDomainError
}

// NewBusinessRuleError 创建业务规则错误
func NewBusinessRuleError(message string) *BusinessRuleErrorType {
	return &BusinessRuleErrorType{
		BaseDomainError: NewDomainError(ErrCodeBusinessRule, message),
	}
}

// ConcurrencyErrorType 并发错误
type ConcurrencyErrorType struct {
	*BaseDomainError
}

// NewConcurrencyError 创建并发错误
func NewConcurrencyError(message string) *ConcurrencyErrorType {
	return &ConcurrencyErrorType{
		BaseDomainError: NewDomainError(ErrCodeConcurrency, message),
	}
}

// InfrastructureErrorType 基础设施错误
type InfrastructureErrorType struct {
	*BaseDomainError
}

// NewInfrastructureError 创建基础设施错误
func NewInfrastructureError(message string) *InfrastructureErrorType {
	return &InfrastructureErrorType{
		BaseDomainError: NewDomainError(ErrCodeInfrastructure, message),
	}
}

// UnauthorizedErrorType 未授权错误
type UnauthorizedErrorType struct {
	*BaseDomainError
}

// NewUnauthorizedError 创建未授权错误
func NewUnauthorizedError(message string) *UnauthorizedErrorType {
	return &UnauthorizedErrorType{
		BaseDomainError: NewDomainError(ErrCodeUnauthorized, message),
	}
}

// ForbiddenErrorType 禁止访问错误
type ForbiddenErrorType struct {
	*BaseDomainError
}

// NewForbiddenError 创建禁止访问错误
func NewForbiddenError(message string) *ForbiddenErrorType {
	return &ForbiddenErrorType{
		BaseDomainError: NewDomainError(ErrCodeForbidden, message),
	}
}

// 错误类型检查函数

// IsNotFoundError 检查是否为未找到错误
func IsNotFoundError(err error) bool {
	_, ok := err.(*NotFoundErrorType)
	return ok
}

// IsValidationError 检查是否为验证错误
func IsValidationError(err error) bool {
	_, ok := err.(*ValidationErrorType)
	return ok
}

// IsBusinessRuleError 检查是否为业务规则错误
func IsBusinessRuleError(err error) bool {
	_, ok := err.(*BusinessRuleErrorType)
	return ok
}

// IsAlreadyExistsError 检查是否为已存在错误
func IsAlreadyExistsError(err error) bool {
	_, ok := err.(*AlreadyExistsErrorType)
	return ok
}

// IsUnauthorizedError 检查是否为未授权错误
func IsUnauthorizedError(err error) bool {
	_, ok := err.(*UnauthorizedErrorType)
	return ok
}

// IsForbiddenError 检查是否为禁止访问错误
func IsForbiddenError(err error) bool {
	_, ok := err.(*ForbiddenErrorType)
	return ok
}