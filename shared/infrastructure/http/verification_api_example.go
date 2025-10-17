package http

import (
	"moeserver/internal/contexts/identity_verification/application"
	"moeserver/shared/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// 使用示例：如何注册认证状态检查接口

func RegisterVerificationCheckRoute(
	router *gin.RouterGroup,
	verificationService *application.IdentityVerificationService,
	logger logging.Logger,
) {
	// 创建认证状态检查器
	checker := NewVerificationChecker(verificationService, logger)

	// 注册检查接口
	router.GET("/verification/check", checker.CheckUserVerification)
}

// 前端调用示例：
// GET /api/v1/verification/check
//
// 响应示例：
// 1. 已认证用户：
// {
//   "success": true,
//   "data": {
//     "verified": true,
//     "status": "verified",
//     "user_id": "user123",
//     "can_submit": false,
//     "next_action": "none",
//     "verified_at": null,
//     "access_level": "full"
//   },
//   "message": "已完成实名认证",
//   "timestamp": 1640995200
// }
//
// 2. 未认证用户：
// {
//   "success": true,
//   "data": {
//     "verified": false,
//     "status": "not_verified",
//     "user_id": "user123",
//     "can_submit": true,
//     "next_action": "submit_verification",
//     "submit_url": "/api/v1/identity/submit",
//     "access_level": "limited"
//   },
//   "message": "未完成实名认证",
//   "timestamp": 1640995200
// }
//
// 3. 未登录用户：
// {
//   "success": true,
//   "data": {
//     "verified": false,
//     "status": "not_authenticated",
//     "user_id": null,
//     "can_submit": false,
//     "next_action": "login"
//   },
//   "message": "用户未登录",
//   "timestamp": 1640995200
// }
//
// 4. 检查失败：
// {
//   "success": true,
//   "data": {
//     "verified": false,
//     "status": "check_failed",
//     "user_id": "user123",
//     "can_submit": true,
//     "next_action": "retry"
//   },
//   "message": "认证状态检查失败，请稍后重试",
//   "timestamp": 1640995200
// }
//
// 字段说明：
// - success: 接口调用是否成功
// - data.verified: 用户是否已完成实名认证
// - data.status: 认证状态 (verified/not_verified/not_authenticated/check_failed)
// - data.user_id: 用户ID，未登录时为null
// - data.can_submit: 是否可以提交认证申请
// - data.next_action: 建议的下一步操作 (none/submit_verification/login/retry)
// - data.submit_url: 提交认证的接口地址（仅在can_submit为true时提供）
// - data.access_level: 访问级别 (full/limited)
// - message: 人类可读的状态描述
// - timestamp: 响应时间戳
