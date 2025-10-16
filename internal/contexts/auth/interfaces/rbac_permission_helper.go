package interfaces

import (
	"context"
	"net/http"

	"moeserver/internal/contexts/auth/application"

	"github.com/gin-gonic/gin"
)

// RBACPermissionHelper RBAC权限检查辅助器
type RBACPermissionHelper struct {
	rbacService application.RBACPermissionService
}

// NewRBACPermissionHelper 创建RBAC权限检查辅助器
func NewRBACPermissionHelper(rbacService application.RBACPermissionService) *RBACPermissionHelper {
	return &RBACPermissionHelper{
		rbacService: rbacService,
	}
}

// CheckPermission 检查用户权限
func (h *RBACPermissionHelper) CheckPermission(ctx context.Context, userID, permission string) (bool, error) {
	if h.rbacService == nil {
		// 如果RBAC服务未配置，返回false（安全默认）
		return false, nil
	}

	result, err := h.rbacService.ValidateUserPermission(ctx, userID, permission)
	if err != nil {
		return false, err
	}

	return result.HasPermission, nil
}

// CheckAnyPermission 检查用户是否拥有任意一个权限
func (h *RBACPermissionHelper) CheckAnyPermission(ctx context.Context, userID string, permissions []string) (bool, error) {
	if h.rbacService == nil {
		return false, nil
	}

	for _, permission := range permissions {
		hasPermission, err := h.CheckPermission(ctx, userID, permission)
		if err != nil {
			continue // 跳过错误的权限检查
		}
		if hasPermission {
			return true, nil
		}
	}

	return false, nil
}

// CheckAllPermissions 检查用户是否拥有所有权限
func (h *RBACPermissionHelper) CheckAllPermissions(ctx context.Context, userID string, permissions []string) (bool, error) {
	if h.rbacService == nil {
		return false, nil
	}

	for _, permission := range permissions {
		hasPermission, err := h.CheckPermission(ctx, userID, permission)
		if err != nil {
			return false, err
		}
		if !hasPermission {
			return false, nil
		}
	}

	return true, nil
}

// RequirePermission 权限检查中间件
func (h *RBACPermissionHelper) RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := GetCurrentUserID(c)
		if userID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "用户未认证",
			})
			c.Abort()
			return
		}

		hasPermission, err := h.CheckPermission(c.Request.Context(), userID, permission)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error":   "权限检查失败",
				"details": err.Error(),
			})
			c.Abort()
			return
		}

		if !hasPermission {
			c.JSON(http.StatusForbidden, gin.H{
				"error":      "权限不足",
				"permission": permission,
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireAnyPermission 要求任意一个权限的中间件
func (h *RBACPermissionHelper) RequireAnyPermission(permissions []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := GetCurrentUserID(c)
		if userID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "用户未认证",
			})
			c.Abort()
			return
		}

		hasPermission, err := h.CheckAnyPermission(c.Request.Context(), userID, permissions)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error":   "权限检查失败",
				"details": err.Error(),
			})
			c.Abort()
			return
		}

		if !hasPermission {
			c.JSON(http.StatusForbidden, gin.H{
				"error":       "权限不足",
				"permissions": permissions,
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// RequireAllPermissions 要求所有权限的中间件
func (h *RBACPermissionHelper) RequireAllPermissions(permissions []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := GetCurrentUserID(c)
		if userID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "用户未认证",
			})
			c.Abort()
			return
		}

		hasPermission, err := h.CheckAllPermissions(c.Request.Context(), userID, permissions)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error":   "权限检查失败",
				"details": err.Error(),
			})
			c.Abort()
			return
		}

		if !hasPermission {
			c.JSON(http.StatusForbidden, gin.H{
				"error":       "权限不足",
				"permissions": permissions,
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// CheckPermissionInHandler 在处理器中检查权限的辅助函数
func (h *RBACPermissionHelper) CheckPermissionInHandler(c *gin.Context, permission string) bool {
	userID := GetCurrentUserID(c)
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "用户未认证",
		})
		return false
	}

	hasPermission, err := h.CheckPermission(c.Request.Context(), userID, permission)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "权限检查失败",
			"details": err.Error(),
		})
		return false
	}

	if !hasPermission {
		c.JSON(http.StatusForbidden, gin.H{
			"error":      "权限不足",
			"permission": permission,
		})
		return false
	}

	return true
}

// CheckAnyPermissionInHandler 在处理器中检查任意权限的辅助函数
func (h *RBACPermissionHelper) CheckAnyPermissionInHandler(c *gin.Context, permissions []string) bool {
	userID := GetCurrentUserID(c)
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "用户未认证",
		})
		return false
	}

	hasPermission, err := h.CheckAnyPermission(c.Request.Context(), userID, permissions)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "权限检查失败",
			"details": err.Error(),
		})
		return false
	}

	if !hasPermission {
		c.JSON(http.StatusForbidden, gin.H{
			"error":       "权限不足",
			"permissions": permissions,
		})
		return false
	}

	return true
}

// TOTP相关权限常量
const (
	// 基础TOTP权限
	PermissionTOTPEnable  = "totp:enable"
	PermissionTOTPDisable = "totp:disable"
	PermissionTOTPView    = "totp:view"
	PermissionTOTPManage  = "totp:manage"

	// TOTP管理员权限
	PermissionTOTPAdmin        = "totp:admin"
	PermissionTOTPManageOthers = "totp:manage_others"
	PermissionTOTPViewOthers   = "totp:view_others"
	PermissionTOTPForceDisable = "totp:force_disable"

	// TOTP安全权限
	PermissionTOTPSecurity        = "totp:security"
	PermissionTOTPSecurityView    = "totp:security:view"
	PermissionTOTPSecurityManage  = "totp:security:manage"
	PermissionTOTPSecurityAnalyze = "totp:security:analyze"
	PermissionTOTPSecurityUnlock  = "totp:security:unlock"

	// TOTP监控权限
	PermissionTOTPMonitor      = "totp:monitor"
	PermissionTOTPMonitorView  = "totp:monitor:view"
	PermissionTOTPMonitorStats = "totp:monitor:stats"
	PermissionTOTPMonitorReset = "totp:monitor:reset"

	// 系统级权限
	PermissionSystemAdmin = "system:admin"
	PermissionSystemView  = "system:view"
)

// GetTOTPAdminPermissions 获取TOTP管理员权限列表
func GetTOTPAdminPermissions() []string {
	return []string{
		PermissionTOTPAdmin,
		PermissionSystemAdmin,
	}
}

// GetTOTPSecurityPermissions 获取TOTP安全权限列表
func GetTOTPSecurityPermissions() []string {
	return []string{
		PermissionTOTPSecurity,
		PermissionTOTPSecurityView,
		PermissionTOTPAdmin,
		PermissionSystemAdmin,
	}
}

// GetTOTPMonitoringPermissions 获取TOTP监控权限列表
func GetTOTPMonitoringPermissions() []string {
	return []string{
		PermissionTOTPMonitor,
		PermissionTOTPMonitorView,
		PermissionTOTPAdmin,
		PermissionSystemAdmin,
	}
}
