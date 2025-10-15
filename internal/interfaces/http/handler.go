package http

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"moeserver/internal/application"
	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// BaseHandler HTTP处理器基类
type BaseHandler struct {
	logger    logging.Logger
	formatter *ResponseFormatter
	validator *RequestValidator
}

// NewBaseHandler 创建基础处理器
func NewBaseHandler(logger logging.Logger) *BaseHandler {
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
			logging.NewField("error", err.Error()),
			logging.NewField("path", c.Request.URL.Path))
		return fmt.Errorf("invalid JSON format: %w", err)
	}
	return nil
}

// BindQuery 绑定查询参数
func (h *BaseHandler) BindQuery(c *gin.Context, obj interface{}) error {
	if err := c.ShouldBindQuery(obj); err != nil {
		h.logger.Warn("Query binding failed",
			logging.NewField("error", err.Error()),
			logging.NewField("path", c.Request.URL.Path))
		return fmt.Errorf("invalid query parameters: %w", err)
	}
	return nil
}

// BindURI 绑定URI参数
func (h *BaseHandler) BindURI(c *gin.Context, obj interface{}) error {
	if err := c.ShouldBindUri(obj); err != nil {
		h.logger.Warn("URI binding failed",
			logging.NewField("error", err.Error()),
			logging.NewField("path", c.Request.URL.Path))
		return fmt.Errorf("invalid URI parameters: %w", err)
	}
	return nil
}

// ValidateRequest 验证请求
func (h *BaseHandler) ValidateRequest(request interface{}) error {
	// 首先使用内置验证器验证
	if err := h.validator.ValidateStruct(request); err != nil {
		return err
	}

	// 然后使用DTO自定义验证
	if validator, ok := request.(application.DTO); ok {
		return validator.Validate()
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
func (h *BaseHandler) GetPaginationParams(c *gin.Context) *application.PaginationRequest {
	page := 1
	pageSize := 20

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

	return application.NewPaginationRequest(page, pageSize)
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

// GetUserRole 获取用户角色
func (h *BaseHandler) GetUserRole(c *gin.Context) (string, error) {
	userRole, exists := c.Get("user_role")
	if !exists {
		return "", fmt.Errorf("user role not found in context")
	}

	role, ok := userRole.(string)
	if !ok {
		return "", fmt.Errorf("invalid user role type")
	}

	return role, nil
}

// HandleError 处理错误
func (h *BaseHandler) HandleError(c *gin.Context, err error) {
	h.logger.Error("处理器错误",
		logging.NewField("error", err.Error()),
		logging.NewField("path", c.Request.URL.Path),
		logging.NewField("method", c.Request.Method))

	// 根据错误类型返回适当的响应
	switch e := err.(type) {
	case *domain.ValidationError:
		h.formatter.ValidationError(c, e)
	case *domain.NotFoundError:
		h.formatter.NotFound(c, e.Message())
	case *domain.UnauthorizedError:
		h.formatter.Unauthorized(c, e.Message())
	case *domain.ForbiddenError:
		h.formatter.Forbidden(c, e.Message())
	case *domain.BusinessRuleError:
		h.formatter.Error(c, http.StatusBadRequest, e, "业务规则违反")
	case *domain.InvalidStateError:
		h.formatter.Error(c, http.StatusConflict, e, "状态冲突")
	case *domain.ConcurrencyError:
		h.formatter.Error(c, http.StatusConflict, e, "并发冲突")
	case *domain.AlreadyExistsError:
		h.formatter.Error(c, http.StatusConflict, e, "资源已存在")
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
func (h *BaseHandler) PaginatedResponse(c *gin.Context, response *application.PaginationResponse[interface{}]) {
	meta := NewPaginationMeta(response.Page, response.PageSize, response.Total)
	h.formatter.PaginatedResponse(c, response.Data, meta)
}
