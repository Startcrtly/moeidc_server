package http

import (
	"fmt"
	"net/http"
	"time"

	"moeserver/internal/domain"

	"github.com/gin-gonic/gin"
)

// APIResponse 统一API响应结构
type APIResponse struct {
	Success   bool                   `json:"success"`
	Data      interface{}            `json:"data,omitempty"`
	Message   string                 `json:"message,omitempty"`
	Error     *ErrorInfo             `json:"error,omitempty"`
	Meta      map[string]interface{} `json:"meta,omitempty"`
	RequestID string                 `json:"request_id,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
}

// ErrorInfo 错误信息
type ErrorInfo struct {
	Code    string                 `json:"code"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

// PaginationMeta 分页元数据
type PaginationMeta struct {
	Page       int  `json:"page"`
	PageSize   int  `json:"page_size"`
	Total      int  `json:"total"`
	TotalPages int  `json:"total_pages"`
	HasNext    bool `json:"has_next"`
	HasPrev    bool `json:"has_prev"`
}

// NewPaginationMeta 创建分页元数据
func NewPaginationMeta(page, pageSize, total int) *PaginationMeta {
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages == 0 {
		totalPages = 1
	}

	return &PaginationMeta{
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
		HasNext:    page < totalPages,
		HasPrev:    page > 1,
	}
}

// ResponseFormatter 响应格式化器
type ResponseFormatter struct {
	includeRequestID bool
	includeTimestamp bool
}

// NewResponseFormatter 创建响应格式化器
func NewResponseFormatter() *ResponseFormatter {
	return &ResponseFormatter{
		includeRequestID: true,
		includeTimestamp: true,
	}
}

// Success 成功响应
func (rf *ResponseFormatter) Success(c *gin.Context, data interface{}, message ...string) {
	response := APIResponse{
		Success:   true,
		Data:      data,
		Timestamp: time.Now().UTC(),
	}

	if len(message) > 0 {
		response.Message = message[0]
	}

	if rf.includeRequestID {
		if requestID, exists := c.Get("request_id"); exists {
			if id, ok := requestID.(string); ok {
				response.RequestID = id
			}
		}
	}

	c.JSON(http.StatusOK, response)
}

// Created 创建成功响应
func (rf *ResponseFormatter) Created(c *gin.Context, data interface{}, message ...string) {
	response := APIResponse{
		Success:   true,
		Data:      data,
		Timestamp: time.Now().UTC(),
	}

	if len(message) > 0 {
		response.Message = message[0]
	} else {
		response.Message = "资源创建成功"
	}

	if rf.includeRequestID {
		if requestID, exists := c.Get("request_id"); exists {
			if id, ok := requestID.(string); ok {
				response.RequestID = id
			}
		}
	}

	c.JSON(http.StatusCreated, response)
}

// Error 错误响应
func (rf *ResponseFormatter) Error(c *gin.Context, statusCode int, err error, message ...string) {
	response := APIResponse{
		Success:   false,
		Timestamp: time.Now().UTC(),
	}

	// 设置错误信息
	errorInfo := &ErrorInfo{
		Message: err.Error(),
	}

	// 处理领域错误
	if domainErr, ok := err.(domain.DomainError); ok {
		errorInfo.Code = domainErr.Code()
		errorInfo.Message = domainErr.Message()
		errorInfo.Details = domainErr.Details()
	} else {
		errorInfo.Code = rf.getErrorCodeByStatus(statusCode)
	}

	response.Error = errorInfo

	if len(message) > 0 {
		response.Message = message[0]
	}

	if rf.includeRequestID {
		if requestID, exists := c.Get("request_id"); exists {
			if id, ok := requestID.(string); ok {
				response.RequestID = id
			}
		}
	}

	c.JSON(statusCode, response)
}

// ValidationError 验证错误响应
func (rf *ResponseFormatter) ValidationError(c *gin.Context, err error) {
	rf.Error(c, http.StatusBadRequest, err, "请求参数验证失败")
}

// NotFound 未找到响应
func (rf *ResponseFormatter) NotFound(c *gin.Context, message string) {
	response := APIResponse{
		Success:   false,
		Message:   message,
		Timestamp: time.Now().UTC(),
		Error: &ErrorInfo{
			Code:    domain.ErrCodeNotFound,
			Message: message,
		},
	}

	if rf.includeRequestID {
		if requestID, exists := c.Get("request_id"); exists {
			if id, ok := requestID.(string); ok {
				response.RequestID = id
			}
		}
	}

	c.JSON(http.StatusNotFound, response)
}

// Unauthorized 未授权响应
func (rf *ResponseFormatter) Unauthorized(c *gin.Context, message string) {
	response := APIResponse{
		Success:   false,
		Message:   message,
		Timestamp: time.Now().UTC(),
		Error: &ErrorInfo{
			Code:    domain.ErrCodeUnauthorized,
			Message: message,
		},
	}

	if rf.includeRequestID {
		if requestID, exists := c.Get("request_id"); exists {
			if id, ok := requestID.(string); ok {
				response.RequestID = id
			}
		}
	}

	// 添加WWW-Authenticate头
	c.Header("WWW-Authenticate", "Bearer realm=\"api\"")

	c.JSON(http.StatusUnauthorized, response)
}

// Forbidden 禁止访问响应
func (rf *ResponseFormatter) Forbidden(c *gin.Context, message string) {
	response := APIResponse{
		Success:   false,
		Message:   message,
		Timestamp: time.Now().UTC(),
		Error: &ErrorInfo{
			Code:    domain.ErrCodeForbidden,
			Message: message,
		},
	}

	if rf.includeRequestID {
		if requestID, exists := c.Get("request_id"); exists {
			if id, ok := requestID.(string); ok {
				response.RequestID = id
			}
		}
	}

	// 添加Retry-After头，提示用户稍后重试
	c.Header("Retry-After", "60")

	c.JSON(http.StatusForbidden, response)
}

// InternalError 内部错误响应
func (rf *ResponseFormatter) InternalError(c *gin.Context, err error) {
	rf.Error(c, http.StatusInternalServerError, err, "内部服务器错误")
}

// PaginatedResponse 分页响应
func (rf *ResponseFormatter) PaginatedResponse(c *gin.Context, data interface{}, pagination *PaginationMeta) {
	response := APIResponse{
		Success:   true,
		Data:      data,
		Timestamp: time.Now().UTC(),
	}

	if rf.includeRequestID {
		if requestID, exists := c.Get("request_id"); exists {
			if id, ok := requestID.(string); ok {
				response.RequestID = id
			}
		}
	}

	// 添加分页信息到响应头
	if pagination != nil {
		c.Header("X-Total-Count", fmt.Sprintf("%d", pagination.Total))
		c.Header("X-Page", fmt.Sprintf("%d", pagination.Page))
		c.Header("X-Page-Size", fmt.Sprintf("%d", pagination.PageSize))
		c.Header("X-Total-Pages", fmt.Sprintf("%d", pagination.TotalPages))
	}

	c.JSON(http.StatusOK, response)
}

// getErrorCodeByStatus 根据状态码获取错误代码
func (rf *ResponseFormatter) getErrorCodeByStatus(statusCode int) string {
	switch statusCode {
	case http.StatusBadRequest:
		return "BAD_REQUEST"
	case http.StatusUnauthorized:
		return "UNAUTHORIZED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusConflict:
		return "CONFLICT"
	case http.StatusUnprocessableEntity:
		return "UNPROCESSABLE_ENTITY"
	case http.StatusTooManyRequests:
		return "TOO_MANY_REQUESTS"
	case http.StatusInternalServerError:
		return "INTERNAL_ERROR"
	case http.StatusServiceUnavailable:
		return "SERVICE_UNAVAILABLE"
	default:
		return "UNKNOWN_ERROR"
	}
}
