package application

import (
	"context"

	"moeserver/internal/infrastructure/logging"
)

// SimpleAuditLogger 简单审计日志记录器（适配器）
type SimpleAuditLogger struct {
	logger logging.Logger
}

// NewSimpleAuditLogger 创建简单审计日志记录器
func NewSimpleAuditLogger(logger logging.Logger) AuditLogger {
	return &SimpleAuditLogger{
		logger: logger,
	}
}

// LogPermissionCheck 记录权限检查
func (l *SimpleAuditLogger) LogPermissionCheck(ctx context.Context, userID, permission string, result bool, reason string) {
	if result {
		l.logger.Debug("Permission check granted",
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission),
			logging.NewField("reason", reason))
	} else {
		l.logger.Warn("Permission check denied",
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission),
			logging.NewField("reason", reason))
	}
}

// LogPermissionDenied 记录权限拒绝
func (l *SimpleAuditLogger) LogPermissionDenied(ctx context.Context, userID, permission, resource, action, reason string) {
	l.logger.Warn("Permission denied",
		logging.NewField("user_id", userID),
		logging.NewField("permission", permission),
		logging.NewField("resource", resource),
		logging.NewField("action", action),
		logging.NewField("reason", reason))
}

// LogAPIAccessDenied 记录API访问拒绝
func (l *SimpleAuditLogger) LogAPIAccessDenied(ctx context.Context, userID, resource, action, reason string) {
	l.logger.Warn("API access denied",
		logging.NewField("user_id", userID),
		logging.NewField("resource", resource),
		logging.NewField("action", action),
		logging.NewField("reason", reason))
}
