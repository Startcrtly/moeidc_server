package interfaces

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"moeserver/contexts/user/application/dto"
	"moeserver/shared/domain"
	"moeserver/shared/infrastructure"

	"github.com/gin-gonic/gin"
)

// BaseHandler HTTP处理器基类
type BaseHandler struct {
	logger    infrastructure.Logger
	formatter *ResponseFormatter
	validator *RequestValidator
}

// NewBaseHandler 创建基础处理器
func NewBaseHandler(logger infrastructure.Logger) *BaseHandler {
	return &BaseHandler{
		logger:    logger,
		formatter: NewResponseFormatter(),
		validator: NewRequestValidator(),
	}
}

// BindJSON 绑定JSON请求
func (h *BaseHandler) BindJSON(c *gin.Context, obj interface{}) error {
	if err := c.ShouldBindJSON(obj); err != nil {
		h.logger.Warn("JSON binding failed",
			infrastructure.NewField("error", err.Error()),
			infrastructure.NewField("path", c.Request.URL.Path))
		return fmt.Errorf("invalid JSON format: %w", err)
	}
	return nil
}

// BindQuery 绑定查询参数
func (h *BaseHandler) BindQuery(c *gin.Context, obj interface{}) error {
	if err := c.ShouldBindQuery(obj); err != nil {
		h.logger.Warn("Query binding failed",
			infrastructure.NewField("error", err.Error()),
			infrastructure.NewField("path", c.Request.URL.Path))
		return fmt.Errorf("invalid query parameters: %w", err)
	}
	return nil
}

// BindURI 绑定URI参数
func (h *BaseHandler) BindURI(c *gin.Context, obj interface{}) error {
	if err := c.ShouldBindUri(obj); err != nil {
		h.logger.Warn("URI binding failed",
			infrastructure.NewField("error", err.Error()),
			infrastructure.NewField("path", c.Request.URL.Path))
		return fmt.Errorf("invalid URI parameters: %w", err)
	}
	return nil
}

// ValidateRequest 验证请求
func (h *BaseHandler) ValidateRequest(request interface{}) error {
	// 使用内置验证器验证
	if err := h.validator.ValidateStruct(request); err != nil {
		return err
	}
	return nil
}

// BindAndValidateJSON 绑定并验证JSON请求
func (h *BaseHandler) BindAndValidateJSON(c *gin.Context, obj interface{}) error {
	if err := h.BindJSON(c, obj); err != nil {
		return err
	}
	return h.ValidateRequest(obj)
}

// BindAndValidateQuery 绑定并验证查询参数
func (h *BaseHandler) BindAndValidateQuery(c *gin.Context, obj interface{}) error {
	if err := h.BindQuery(c, obj); err != nil {
		return err
	}
	return h.ValidateRequest(obj)
}

// BindAndValidateURI 绑定并验证URI参数
func (h *BaseHandler) BindAndValidateURI(c *gin.Context, obj interface{}) error {
	if err := h.BindURI(c, obj); err != nil {
		return err
	}
	return h.ValidateRequest(obj)
}

// GetPaginationParams 获取分页参数
func (h *BaseHandler) GetPaginationParams(c *gin.Context) (int, int) {
	page := 1
	pageSize := 10

	if pageStr := c.Query("page"); pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			page = p
		}
	}

	if sizeStr := c.Query("page_size"); sizeStr != "" {
		if s, err := strconv.Atoi(sizeStr); err == nil && s > 0 && s <= 100 {
			pageSize = s
		}
	}

	return page, pageSize
}

// GetUserID 获取用户ID
func (h *BaseHandler) GetUserID(c *gin.Context) (string, error) {
	userID, exists := c.Get("user_id")
	if !exists {
		return "", fmt.Errorf("user ID not found in context")
	}

	id, ok := userID.(string)
	if !ok {
		return "", fmt.Errorf("invalid user ID type")
	}

	return id, nil
}

// HandleError 处理错误
func (h *BaseHandler) HandleError(c *gin.Context, err error) {
	h.logger.Error("处理器错误",
		infrastructure.NewField("error", err.Error()),
		infrastructure.NewField("path", c.Request.URL.Path),
		infrastructure.NewField("method", c.Request.Method))

	// 根据错误类型返回适当的响应
	switch e := err.(type) {
	case *domain.ValidationErrorType:
		h.formatter.ValidationError(c, e)
	case *domain.NotFoundErrorType:
		h.formatter.NotFound(c, e.Error())
	case *domain.UnauthorizedErrorType:
		h.formatter.Unauthorized(c, e.Error())
	case *domain.ForbiddenErrorType:
		h.formatter.Forbidden(c, e.Error())
	case *domain.AlreadyExistsErrorType:
		h.formatter.Error(c, http.StatusConflict, e, "资源已存在")
	case *domain.InfrastructureErrorType:
		h.formatter.InternalError(c, e)
	default:
		// 检查是否包含特定错误信息
		errMsg := strings.ToLower(err.Error())
		if strings.Contains(errMsg, "not found") || strings.Contains(errMsg, "未找到") {
			h.formatter.NotFound(c, err.Error())
		} else if strings.Contains(errMsg, "validation") || strings.Contains(errMsg, "验证") {
			h.formatter.ValidationError(c, err)
		} else if strings.Contains(errMsg, "unauthorized") || strings.Contains(errMsg, "未授权") {
			h.formatter.Unauthorized(c, err.Error())
		} else if strings.Contains(errMsg, "forbidden") || strings.Contains(errMsg, "禁止") {
			h.formatter.Forbidden(c, err.Error())
		} else {
			h.formatter.InternalError(c, err)
		}
	}
}

// Success 成功响应
func (h *BaseHandler) Success(c *gin.Context, data interface{}, message ...string) {
	h.formatter.Success(c, data, message...)
}

// Created 创建成功响应
func (h *BaseHandler) Created(c *gin.Context, data interface{}, message ...string) {
	h.formatter.Created(c, data, message...)
}

// PaginatedResponse 分页响应
func (h *BaseHandler) PaginatedResponse(c *gin.Context, response *dto.UserListResponse) {
	meta := NewPaginationMeta(response.Page, response.PageSize, int(response.Total))
	h.formatter.PaginatedResponse(c, response.Users, meta)
}
