package persistence

import (
	"fmt"
	"time"
)

// PostgreSQL18Error PostgreSQL 18 特定错误
type PostgreSQL18Error struct {
	Code       string    `json:"code"`
	Message    string    `json:"message"`
	Feature    string    `json:"feature"`
	Suggestion string    `json:"suggestion"`
	Timestamp  time.Time `json:"timestamp"`
}

// Error 实现error接口
func (e *PostgreSQL18Error) Error() string {
	return fmt.Sprintf("PostgreSQL 18 Error [%s]: %s (Feature: %s)", e.Code, e.Message, e.Feature)
}

// NewPostgreSQL18Error 创建新的PostgreSQL 18错误
func NewPostgreSQL18Error(code, message, feature, suggestion string) *PostgreSQL18Error {
	return &PostgreSQL18Error{
		Code:       code,
		Message:    message,
		Feature:    feature,
		Suggestion: suggestion,
		Timestamp:  time.Now(),
	}
}

// 错误类别常量
const (
	ErrorCategoryAsyncIO       = "async_io"
	ErrorCategoryMonitoring    = "monitoring"
	ErrorCategorySecurity      = "security"
	ErrorCategoryProtocol      = "protocol"
	ErrorCategoryQuery         = "query"
	ErrorCategoryCompatibility = "compatibility"
)

// 常见错误代码
const (
	ErrorCodeAsyncIONotSupported  = "async_io_not_supported"
	ErrorCodeInvalidIOMethod      = "invalid_io_method"
	ErrorCodeIOMethodConfigFailed = "io_method_config_failed"
	ErrorCodeVersionIncompatible  = "version_incompatible"
	ErrorCodeFeatureNotAvailable  = "feature_not_available"
	ErrorCodeConfigurationInvalid = "configuration_invalid"
)

// IsRetryableError 判断错误是否可重试
func IsRetryablePostgreSQL18Error(err error) bool {
	if pg18Err, ok := err.(*PostgreSQL18Error); ok {
		retryableCodes := []string{
			"connection_failed",
			"timeout",
			"temporary_failure",
			"io_method_busy",
		}

		for _, code := range retryableCodes {
			if pg18Err.Code == code {
				return true
			}
		}
	}
	return false
}

// WrapError 包装标准错误为PostgreSQL 18错误
func WrapPostgreSQL18Error(err error, feature string) *PostgreSQL18Error {
	if err == nil {
		return nil
	}

	return &PostgreSQL18Error{
		Code:       "wrapped_error",
		Message:    err.Error(),
		Feature:    feature,
		Suggestion: "Check the underlying error and PostgreSQL 18 configuration",
		Timestamp:  time.Now(),
	}
}
