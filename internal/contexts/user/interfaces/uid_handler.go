package interfaces

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"moeserver/internal/contexts/user/application/dto"
	"moeserver/internal/contexts/user/application/service"
	"moeserver/shared/infrastructure/logging"
)

// UIDHandler UID相关的HTTP处理器
type UIDHandler struct {
	uidService      *service.UIDService
	uidQueryService *service.UIDQueryService
	logger          logging.Logger
}

// NewUIDHandler 创建UID处理器
func NewUIDHandler(
	uidService *service.UIDService,
	uidQueryService *service.UIDQueryService,
	logger logging.Logger,
) *UIDHandler {
	return &UIDHandler{
		uidService:      uidService,
		uidQueryService: uidQueryService,
		logger:          logger,
	}
}

// GetUUIDByUID 通过UID获取UUID
// GET /api/user/uuid/:uid
func (h *UIDHandler) GetUUIDByUID(c *gin.Context) {
	uidStr := c.Param("uid")
	uidValue, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_uid",
			"message": "无效的UID格式",
		})
		return
	}

	response, err := h.uidQueryService.GetUUIDByUID(c.Request.Context(), uidValue)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "lookup_failed",
			"message": "查询失败",
		})
		return
	}

	if !response.Found {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "uid_not_found",
			"message": "UID不存在",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": response,
	})
}

// GetUIDByUUID 通过UUID获取UID
// GET /api/user/uid/:uuid
func (h *UIDHandler) GetUIDByUUID(c *gin.Context) {
	userUUID := c.Param("uuid")
	if userUUID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_uuid",
			"message": "UUID不能为空",
		})
		return
	}

	response, err := h.uidQueryService.GetUIDByUUID(c.Request.Context(), userUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "lookup_failed",
			"message": "查询失败",
		})
		return
	}

	if !response.Found {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "uuid_not_found",
			"message": "用户UUID不存在映射",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": response,
	})
}

// GenerateUID 为用户生成UID
// POST /api/user/uid/generate
func (h *UIDHandler) GenerateUID(c *gin.Context) {
	var request dto.UIDGenerationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_request",
			"message": "请求格式错误",
			"details": err.Error(),
		})
		return
	}

	response, err := h.uidQueryService.GetOrCreateUIDByUUID(c.Request.Context(), request.UserUUID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "generation_failed",
			"message": "生成UID失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": response,
	})
}

// BatchGenerateUIDs 批量生成UID
// POST /api/user/uid/batch-generate
func (h *UIDHandler) BatchGenerateUIDs(c *gin.Context) {
	var request dto.BatchUIDGenerationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_request",
			"message": "请求格式错误",
			"details": err.Error(),
		})
		return
	}

	if len(request.UserUUIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "empty_request",
			"message": "用户UUID列表不能为空",
		})
		return
	}

	response, err := h.uidQueryService.BatchGetOrCreateUIDs(c.Request.Context(), request.UserUUIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "batch_generation_failed",
			"message": "批量生成UID失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": response,
	})
}

// BatchLookupUIDs 批量查询UID
// POST /api/user/uid/batch-lookup
func (h *UIDHandler) BatchLookupUIDs(c *gin.Context) {
	var request dto.BatchUIDLookupRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_request",
			"message": "请求格式错误",
			"details": err.Error(),
		})
		return
	}

	var response *dto.BatchUIDLookupResponse
	var err error

	if len(request.UIDs) > 0 {
		// 通过UID批量查询UUID
		response, err = h.uidQueryService.BatchGetUUIDsByUIDs(c.Request.Context(), request.UIDs)
	} else if len(request.UserUUIDs) > 0 {
		// 通过UUID批量查询UID
		response, err = h.uidQueryService.BatchGetUIDsByUUIDs(c.Request.Context(), request.UserUUIDs)
	} else {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "empty_request",
			"message": "必须提供UID列表或UUID列表",
		})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "batch_lookup_failed",
			"message": "批量查询失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": response,
	})
}

// ValidateUID 验证UID是否存在
// GET /api/user/uid/:uid/validate
func (h *UIDHandler) ValidateUID(c *gin.Context) {
	uidStr := c.Param("uid")
	uidValue, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_uid",
			"message": "无效的UID格式",
		})
		return
	}

	exists, err := h.uidQueryService.ValidateUID(c.Request.Context(), uidValue)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "validation_failed",
			"message": "验证失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"uid":    uidValue,
			"exists": exists,
			"valid":  exists,
		},
	})
}

// SearchUIDs 搜索UID
// GET /api/user/uid/search
func (h *UIDHandler) SearchUIDs(c *gin.Context) {
	request := &dto.UIDSearchRequest{
		UIDPattern: c.Query("pattern"),
		Limit:      10, // 默认限制
		Offset:     0,  // 默认偏移
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 && limit <= 100 {
			request.Limit = limit
		}
	}

	if offsetStr := c.Query("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil && offset >= 0 {
			request.Offset = offset
		}
	}

	response, err := h.uidQueryService.SearchUIDsByPattern(c.Request.Context(), request)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "search_failed",
			"message": "搜索失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": response,
	})
}

// GetUIDStats 获取UID统计信息
// GET /api/user/uid/stats
func (h *UIDHandler) GetUIDStats(c *gin.Context) {
	response, err := h.uidQueryService.GetUIDStats(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "stats_failed",
			"message": "获取统计信息失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": response,
	})
}

// GetMappingDetails 获取映射详细信息
// GET /api/user/uid/:uid/mapping
func (h *UIDHandler) GetMappingDetails(c *gin.Context) {
	uidStr := c.Param("uid")
	uidValue, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_uid",
			"message": "无效的UID格式",
		})
		return
	}

	mapping, err := h.uidQueryService.GetMappingByUID(c.Request.Context(), uidValue)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "mapping_not_found",
			"message": "映射不存在",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": mapping,
	})
}
