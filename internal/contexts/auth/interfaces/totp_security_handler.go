package interfaces

import (
	"net/http"
	"strconv"
	"time"

	"moeserver/internal/contexts/auth/application"

	"github.com/gin-gonic/gin"
)

// TOTPSecurityHandler TOTP安全处理器
type TOTPSecurityHandler struct {
	totpAuthService  *application.TOTPAuthService
	permissionHelper *RBACPermissionHelper
}

// NewTOTPSecurityHandler 创建TOTP安全处理器
func NewTOTPSecurityHandler(
	totpAuthService *application.TOTPAuthService,
	permissionHelper *RBACPermissionHelper,
) *TOTPSecurityHandler {
	return &TOTPSecurityHandler{
		totpAuthService:  totpAuthService,
		permissionHelper: permissionHelper,
	}
}

// GetSecurityMetrics 获取安全指标
// @Summary 获取TOTP安全指标
// @Description 获取TOTP系统的安全指标和统计信息
// @Tags TOTP Security
// @Accept json
// @Produce json
// @Param hours query int false "时间范围（小时）" default(24)
// @Success 200 {object} totp.SecurityMetrics
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/admin/totp/security/metrics [get]
// @Security ApiKeyAuth
func (h *TOTPSecurityHandler) GetSecurityMetrics(c *gin.Context) {
	// 检查安全权限
	if !h.checkSecurityPermission(c) {
		return
	}

	// 解析时间范围参数
	hoursStr := c.DefaultQuery("hours", "24")
	hours, err := strconv.Atoi(hoursStr)
	if err != nil || hours <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "无效的时间范围参数",
		})
		return
	}

	timeRange := time.Duration(hours) * time.Hour

	// 获取TOTP服务
	totpService := h.totpAuthService.GetTOTPService()
	securityService := totpService.GetSecurityService()

	// 获取安全指标
	metrics, err := securityService.GetSecurityMetrics(c.Request.Context(), timeRange)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "获取安全指标失败",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "获取安全指标成功",
		"data":    metrics,
	})
}

// GetUserLockoutInfo 获取用户锁定信息
// @Summary 获取用户锁定信息
// @Description 获取指定用户的账户锁定状态和相关信息
// @Tags TOTP Security
// @Accept json
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} totp.LockoutInfo
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/admin/totp/security/lockout/{user_id} [get]
// @Security ApiKeyAuth
func (h *TOTPSecurityHandler) GetUserLockoutInfo(c *gin.Context) {
	// 检查安全权限
	if !h.checkSecurityPermission(c) {
		return
	}

	userID := c.Param("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "用户ID不能为空",
		})
		return
	}

	// 获取TOTP服务
	totpService := h.totpAuthService.GetTOTPService()
	securityService := totpService.GetSecurityService()

	// 获取锁定信息
	lockoutInfo, err := securityService.GetLockoutInfo(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "获取锁定信息失败",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "获取锁定信息成功",
		"data":    lockoutInfo,
	})
}

// UnlockUser 解锁用户账户
// @Summary 解锁用户账户
// @Description 管理员解锁被锁定的用户账户
// @Tags TOTP Security
// @Accept json
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} map[string]interface{} "解锁成功"
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/admin/totp/security/unlock/{user_id} [post]
// @Security ApiKeyAuth
func (h *TOTPSecurityHandler) UnlockUser(c *gin.Context) {
	// 检查安全管理权限
	if !h.checkSecurityManagePermission(c) {
		return
	}

	userID := c.Param("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "用户ID不能为空",
		})
		return
	}

	// 获取TOTP服务
	totpService := h.totpAuthService.GetTOTPService()
	securityService := totpService.GetSecurityService()

	// 解锁用户
	if err := securityService.UnlockAccount(c.Request.Context(), userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "解锁用户失败",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "用户解锁成功",
		"user_id": userID,
	})
}

// AnalyzeUserBehavior 分析用户行为
// @Summary 分析用户行为
// @Description 分析指定用户的TOTP使用行为和安全风险
// @Tags TOTP Security
// @Accept json
// @Produce json
// @Param user_id path string true "用户ID"
// @Param days query int false "分析天数" default(30)
// @Success 200 {object} totp.UserBehaviorAnalysis
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/admin/totp/security/analyze/{user_id} [get]
// @Security ApiKeyAuth
func (h *TOTPSecurityHandler) AnalyzeUserBehavior(c *gin.Context) {
	// 检查安全分析权限
	if !h.checkSecurityPermission(c) {
		return
	}

	userID := c.Param("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "用户ID不能为空",
		})
		return
	}

	// 解析天数参数
	daysStr := c.DefaultQuery("days", "30")
	days, err := strconv.Atoi(daysStr)
	if err != nil || days <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "无效的天数参数",
		})
		return
	}

	// 获取TOTP服务
	totpService := h.totpAuthService.GetTOTPService()
	securityService := totpService.GetSecurityService()

	// 分析用户行为
	analysis, err := securityService.AnalyzeUserBehavior(c.Request.Context(), userID, days)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "分析用户行为失败",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "用户行为分析完成",
		"data":    analysis,
	})
}

// GetSuspiciousActivity 获取可疑活动报告
// @Summary 获取可疑活动报告
// @Description 获取指定用户的可疑活动检测报告
// @Tags TOTP Security
// @Accept json
// @Produce json
// @Param user_id path string true "用户ID"
// @Success 200 {object} totp.SuspiciousActivityReport
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/admin/totp/security/suspicious/{user_id} [get]
// @Security ApiKeyAuth
func (h *TOTPSecurityHandler) GetSuspiciousActivity(c *gin.Context) {
	// 检查安全权限
	if !h.checkSecurityPermission(c) {
		return
	}

	userID := c.Param("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "用户ID不能为空",
		})
		return
	}

	// 获取TOTP服务
	totpService := h.totpAuthService.GetTOTPService()
	securityService := totpService.GetSecurityService()

	// 检测可疑活动
	report, err := securityService.DetectSuspiciousActivity(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "检测可疑活动失败",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "可疑活动检测完成",
		"data":    report,
	})
}

// GetIPBehaviorAnalysis 获取IP行为分析
// @Summary 获取IP行为分析
// @Description 分析指定IP地址的行为模式和风险等级
// @Tags TOTP Security
// @Accept json
// @Produce json
// @Param ip query string true "IP地址"
// @Success 200 {object} totp.IPBehaviorAnalysis
// @Failure 400 {object} map[string]interface{} "请求参数错误"
// @Failure 401 {object} map[string]interface{} "未认证"
// @Failure 403 {object} map[string]interface{} "权限不足"
// @Failure 500 {object} map[string]interface{} "内部服务器错误"
// @Router /api/v1/admin/totp/security/ip-analysis [get]
// @Security ApiKeyAuth
func (h *TOTPSecurityHandler) GetIPBehaviorAnalysis(c *gin.Context) {
	// 检查安全权限
	if !h.checkSecurityPermission(c) {
		return
	}

	clientIP := c.Query("ip")
	if clientIP == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "IP地址不能为空",
		})
		return
	}

	// 获取TOTP服务
	totpService := h.totpAuthService.GetTOTPService()
	securityService := totpService.GetSecurityService()

	// 分析IP行为
	analysis, err := securityService.AnalyzeIPBehavior(c.Request.Context(), clientIP)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "分析IP行为失败",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "IP行为分析完成",
		"data":    analysis,
	})
}

// checkSecurityPermission 检查安全权限
func (h *TOTPSecurityHandler) checkSecurityPermission(c *gin.Context) bool {
	if h.permissionHelper == nil {
		// 如果权限检查器未配置，使用基础检查
		return h.checkBasicAdminPermission(c)
	}

	// 检查TOTP安全权限
	return h.permissionHelper.CheckAnyPermissionInHandler(c, GetTOTPSecurityPermissions())
}

// checkSecurityManagePermission 检查安全管理权限
func (h *TOTPSecurityHandler) checkSecurityManagePermission(c *gin.Context) bool {
	if h.permissionHelper == nil {
		return h.checkBasicAdminPermission(c)
	}

	// 检查TOTP安全管理权限
	permissions := []string{
		PermissionTOTPSecurityManage,
		PermissionTOTPAdmin,
		PermissionSystemAdmin,
	}
	return h.permissionHelper.CheckAnyPermissionInHandler(c, permissions)
}

// checkBasicAdminPermission 基础管理员权限检查（降级方案）
func (h *TOTPSecurityHandler) checkBasicAdminPermission(c *gin.Context) bool {
	userID := GetCurrentUserID(c)
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "用户未认证",
		})
		return false
	}

	// 基础检查：这里可以检查用户是否在管理员列表中
	// 或者检查JWT token中的角色信息
	// 暂时返回true，实际部署时应该实现真正的检查逻辑

	// 从上下文中获取用户角色信息
	if roles, exists := c.Get("user_roles"); exists {
		if roleList, ok := roles.([]string); ok {
			for _, role := range roleList {
				if role == "admin" || role == "system" || role == "totp_admin" {
					return true
				}
			}
		}
	}

	// 如果没有找到管理员角色，返回权限不足
	c.JSON(http.StatusForbidden, gin.H{
		"error": "权限不足，需要管理员权限",
	})
	return false
}
