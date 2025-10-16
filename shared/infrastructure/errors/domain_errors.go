package errors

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
	Details() map[string]any
}

// BaseDomainError 基础领域错误
type BaseDomainError struct {
	code    string
	message string
	details map[string]any
}

// NewDomainError 创建领域错误
func NewDomainError(code, message string) *BaseDomainError {
	return &BaseDomainError{
		code:    code,
		message: message,
		details: make(map[string]any),
	}
}

// NewDomainErrorWithDetails 创建带详情的领域错误
func NewDomainErrorWithDetails(code, message string, details map[string]any) *BaseDomainError {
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
func (e *BaseDomainError) Details() map[string]any {
	return e.details
}

// WithDetail 添加错误详情
func (e *BaseDomainError) WithDetail(key string, value any) *BaseDomainError {
	e.details[key] = value
	return e
}

// 预定义的领域错误

// ValidationError 验证错误
type ValidationError struct {
	*BaseDomainError
}

// NewValidationError 创建验证错误
func NewValidationError(message string) *ValidationError {
	return &ValidationError{
		BaseDomainError: NewDomainError(ErrCodeValidation, message),
	}
}

// NotFoundError 未找到错误
type NotFoundError struct {
	*BaseDomainError
}

// NewNotFoundError 创建未找到错误
func NewNotFoundError(resource string) *NotFoundError {
	return &NotFoundError{
		BaseDomainError: NewDomainError(ErrCodeNotFound, fmt.Sprintf("%s not found", resource)),
	}
}

// AlreadyExistsError 已存在错误
type AlreadyExistsError struct {
	*BaseDomainError
}

// NewAlreadyExistsError 创建已存在错误
func NewAlreadyExistsError(resource string) *AlreadyExistsError {
	return &AlreadyExistsError{
		BaseDomainError: NewDomainError(ErrCodeAlreadyExists, fmt.Sprintf("%s already exists", resource)),
	}
}

// InvalidStateError 无效状态错误
type InvalidStateError struct {
	*BaseDomainError
}

// NewInvalidStateError 创建无效状态错误
func NewInvalidStateError(message string) *InvalidStateError {
	return &InvalidStateError{
		BaseDomainError: NewDomainError(ErrCodeInvalidState, message),
	}
}

// BusinessRuleError 业务规则错误
type BusinessRuleError struct {
	*BaseDomainError
}

// NewBusinessRuleError 创建业务规则错误
func NewBusinessRuleError(message string) *BusinessRuleError {
	return &BusinessRuleError{
		BaseDomainError: NewDomainError(ErrCodeBusinessRule, message),
	}
}

// ConcurrencyError 并发错误
type ConcurrencyError struct {
	*BaseDomainError
}

// NewConcurrencyError 创建并发错误
func NewConcurrencyError(message string) *ConcurrencyError {
	return &ConcurrencyError{
		BaseDomainError: NewDomainError(ErrCodeConcurrency, message),
	}
}

// InfrastructureError 基础设施错误
type InfrastructureError struct {
	*BaseDomainError
}

// NewInfrastructureError 创建基础设施错误
func NewInfrastructureError(message string) *InfrastructureError {
	return &InfrastructureError{
		BaseDomainError: NewDomainError(ErrCodeInfrastructure, message),
	}
}

// UnauthorizedError 未授权错误
type UnauthorizedError struct {
	*BaseDomainError
}

// NewUnauthorizedError 创建未授权错误
func NewUnauthorizedError(message string) *UnauthorizedError {
	return &UnauthorizedError{
		BaseDomainError: NewDomainError(ErrCodeUnauthorized, message),
	}
}

// ForbiddenError 禁止访问错误
type ForbiddenError struct {
	*BaseDomainError
}

// NewForbiddenError 创建禁止访问错误
func NewForbiddenError(message string) *ForbiddenError {
	return &ForbiddenError{
		BaseDomainError: NewDomainError(ErrCodeForbidden, message),
	}
}

// 错误类型检查函数

// IsNotFoundError 检查是否为未找到错误
func IsNotFoundError(err error) bool {
	_, ok := err.(*NotFoundError)
	return ok
}

// IsValidationError 检查是否为验证错误
func IsValidationError(err error) bool {
	_, ok := err.(*ValidationError)
	return ok
}

// IsBusinessRuleError 检查是否为业务规则错误
func IsBusinessRuleError(err error) bool {
	_, ok := err.(*BusinessRuleError)
	return ok
}

// IsAlreadyExistsError 检查是否为已存在错误
func IsAlreadyExistsError(err error) bool {
	_, ok := err.(*AlreadyExistsError)
	return ok
}

// IsUnauthorizedError 检查是否为未授权错误
func IsUnauthorizedError(err error) bool {
	_, ok := err.(*UnauthorizedError)
	return ok
}

// IsForbiddenError 检查是否为禁止访问错误
func IsForbiddenError(err error) bool {
	_, ok := err.(*ForbiddenError)
	return ok
}

// IsInvalidStateError 检查是否为无效状态错误
func IsInvalidStateError(err error) bool {
	_, ok := err.(*InvalidStateError)
	return ok
}

// IsConcurrencyError 检查是否为并发错误
func IsConcurrencyError(err error) bool {
	_, ok := err.(*ConcurrencyError)
	return ok
}

// IsInfrastructureError 检查是否为基础设施错误
func IsInfrastructureError(err error) bool {
	_, ok := err.(*InfrastructureError)
	return ok
}