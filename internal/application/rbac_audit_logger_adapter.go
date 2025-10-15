package application

import (
	"context"
	"moeserver/internal/infrastructure/logging"
	"moeserver/internal/infrastructure/persistence"
)

// RBACAuditLoggerAdapter RBAC审计日志适配器
// 将基础设施层的 GormRBACAuditLogger 适配到应用层的 AuditLogger 接口
type RBACAuditLoggerAdapter struct {
	rbacLogger persistence.RBACAuditLogger
	logger     logging.Logger
}

// NewRBACAuditLoggerAdapter 创建RBAC审计日志适配器
func NewRBACAuditLoggerAdapter(rbacLogger persistence.RBACAuditLogger, logger logging.Logger) AuditLogger {
	return &RBACAuditLoggerAdapter{
		rbacLogger: rbacLogger,
		logger:     logger,
	}
}

// LogPermissionCheck 记录权限检查
func (a *RBACAuditLoggerAdapter) LogPermissionCheck(ctx context.Context, userID, permission string, result bool, reason string) {
	// 从上下文中获取请求信息
	contextInfo := a.extractContextInfo(ctx, userID)
	
	// 创建权限检查信息
	checkInfo := &persistence.RBACPermissionCheckInfo{
		PermissionCode: permission,
		Resource:       "", // 从上下文中提取或设置默认值
		Action:         "check",
		Result:         result,
		Reason:         reason,
		Duration:       0, // 可以从上下文中获取或计算
	}
	
	// 记录到RBAC审计日志
	if err := a.rbacLogger.LogPermissionCheck(ctx, contextInfo, checkInfo); err != nil {
		a.logger.Error("Failed to log permission check", 
			logging.NewField("error", err.Error()),
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission))
	}
}

// LogPermissionDenied 记录权限拒绝
func (a *RBACAuditLoggerAdapter) LogPermissionDenied(ctx context.Context, userID, permission, resource, action, reason string) {
	// 从上下文中获取请求信息
	contextInfo := a.extractContextInfo(ctx, userID)
	
	// 记录权限拒绝
	if err := a.rbacLogger.LogPermissionDenied(ctx, contextInfo, permission, resource, reason); err != nil {
		a.logger.Error("Failed to log permission denied", 
			logging.NewField("error", err.Error()),
			logging.NewField("user_id", userID),
			logging.NewField("permission", permission),
			logging.NewField("resource", resource),
			logging.NewField("action", action))
	}
}

// LogAPIAccessDenied 记录API访问拒绝
func (a *RBACAuditLoggerAdapter) LogAPIAccessDenied(ctx context.Context, userID, resource, action, reason string) {
	// 从上下文中获取请求信息
	contextInfo := a.extractContextInfo(ctx, userID)
	
	// 记录权限拒绝（API访问拒绝可以视为权限拒绝的一种）
	permission := resource + ":" + action // 构造权限代码
	if err := a.rbacLogger.LogPermissionDenied(ctx, contextInfo, permission, resource, reason); err != nil {
		a.logger.Error("Failed to log API access denied", 
			logging.NewField("error", err.Error()),
			logging.NewField("user_id", userID),
			logging.NewField("resource", resource),
			logging.NewField("action", action))
	}
}

// extractContextInfo 从上下文中提取RBAC上下文信息
func (a *RBACAuditLoggerAdapter) extractContextInfo(ctx context.Context, userID string) *persistence.RBACContextInfo {
	contextInfo := &persistence.RBACContextInfo{
		UserID: userID,
	}
	
	// 尝试从上下文中提取更多信息
	if sessionID := a.getStringFromContext(ctx, "session_id"); sessionID != "" {
		contextInfo.SessionID = sessionID
	}
	
	if ipAddress := a.getStringFromContext(ctx, "ip_address"); ipAddress != "" {
		contextInfo.IPAddress = ipAddress
	}
	
	if userAgent := a.getStringFromContext(ctx, "user_agent"); userAgent != "" {
		contextInfo.UserAgent = userAgent
	}
	
	return contextInfo
}

// getStringFromContext 从上下文中获取字符串值
func (a *RBACAuditLoggerAdapter) getStringFromContext(ctx context.Context, key string) string {
	if value := ctx.Value(key); value != nil {
		if str, ok := value.(string); ok {
			return str
		}
	}
	return ""
}

// Shutdown 优雅关闭（如果底层实现支持）
func (a *RBACAuditLoggerAdapter) Shutdown(ctx context.Context) error {
	if shutdownable, ok := a.rbacLogger.(interface {
		Shutdown(context.Context) error
	}); ok {
		return shutdownable.Shutdown(ctx)
	}
	return nil
}

// GetStats 获取统计信息（如果底层实现支持）
func (a *RBACAuditLoggerAdapter) GetStats() interface{} {
	if statsProvider, ok := a.rbacLogger.(interface {
		GetStats() persistence.AsyncProcessorStats
	}); ok {
		return statsProvider.GetStats()
	}
	return nil
}