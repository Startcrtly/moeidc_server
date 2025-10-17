package http

import (
	"context"
	"net/http"
	"time"

	"moeserver/internal/contexts/identity_verification/application"
	"moeserver/shared/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// VerificationChecker 实名认证状态检查器
type VerificationChecker struct {
	verificationService *application.IdentityVerificationService
	logger              logging.Logger
}

// NewVerificationChecker 创建认证状态检查器
func NewVerificationChecker(
	verificationService *application.IdentityVerificationService,
	logger logging.Logger,
) *VerificationChecker {
	return &VerificationChecker{
		verificationService: verificationService,
		logger:              logger,
	}
}

// CheckUserVerification 检查用户实名认证状态
func (v *VerificationChecker) CheckUserVerification(c *gin.Context) {
	// 提取用户ID
	userID := v.extractUserID(c)
	if userID == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": gin.H{
				"verified":    false,
				"status":      "not_authenticated",
				"user_id":     nil,
				"can_submit":  false,
				"next_action": "login",
			},
			"message":   "用户未登录",
			"timestamp": time.Now().Unix(),
		})
		return
	}

	// 检查认证状态
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	isVerified, err := v.verificationService.IsUserVerified(ctx, userID)
	if err != nil {
		v.logger.Error("Failed to check verification status",
			logging.NewField("error", err.Error()),
			logging.NewField("user_id", userID))

		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": gin.H{
				"verified":    false,
				"status":      "check_failed",
				"user_id":     userID,
				"can_submit":  true,
				"next_action": "retry",
			},
			"message":   "认证状态检查失败，请稍后重试",
			"timestamp": time.Now().Unix(),
		})
		return
	}

	// 返回认证状态
	if isVerified {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": gin.H{
				"verified":     true,
				"status":       "verified",
				"user_id":      userID,
				"can_submit":   false,
				"next_action":  "none",
				"verified_at":  nil, // 可以从服务中获取具体时间
				"access_level": "full",
			},
			"message":   "已完成实名认证",
			"timestamp": time.Now().Unix(),
		})
	} else {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": gin.H{
				"verified":     false,
				"status":       "not_verified",
				"user_id":      userID,
				"can_submit":   true,
				"next_action":  "submit_verification",
				"submit_url":   "/api/v1/identity/submit",
				"access_level": "limited",
			},
			"message":   "未完成实名认证",
			"timestamp": time.Now().Unix(),
		})
	}
}

// extractUserID 从请求上下文中提取用户ID
func (v *VerificationChecker) extractUserID(c *gin.Context) string {
	// 从JWT声明中获取用户ID
	if claims, exists := c.Get("auth:claims"); exists {
		if jwtClaims, ok := claims.(map[string]interface{}); ok {
			if userID, exists := jwtClaims["user_id"]; exists {
				if uid, ok := userID.(string); ok && uid != "" {
					return uid
				}
			}
			if sub, exists := jwtClaims["sub"]; exists {
				if uid, ok := sub.(string); ok && uid != "" {
					return uid
				}
			}
		}
	}

	// 从认证用户对象中获取用户ID
	if user, exists := c.Get("auth:user"); exists {
		if authUser, ok := user.(map[string]interface{}); ok {
			if userID, exists := authUser["id"]; exists {
				if uid, ok := userID.(string); ok && uid != "" {
					return uid
				}
			}
		}
	}

	return ""
}
