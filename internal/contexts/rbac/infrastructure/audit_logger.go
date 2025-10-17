package infrastructure

import (
	"context"
	"encoding/json"
	"time"

	"moeserver/internal/contexts/rbac/application"
	"moeserver/shared/infrastructure/logging"

	"github.com/google/uuid"
)

// AuditLogger 审计日志实现
type AuditLogger struct {
	logger          logging.Logger
	auditRepository application.AuditRepository
}

// 确保AuditLogger实现了application.AuditLogger接口
var _ application.AuditLogger = (*AuditLogger)(nil)

// NewAuditLogger 创建审计日志实例
func NewAuditLogger(logger logging.Logger, auditRepository application.AuditRepository) *AuditLogger {
	return &AuditLogger{
		logger:          logger,
		auditRepository: auditRepository,
	}
}

// AuditLogEntry 审计日志条目
type AuditLogEntry struct {
	Timestamp  time.Time              `json:"timestamp"`
	EventType  string                 `json:"event_type"`
	UserID     string                 `json:"user_id,omitempty"`
	Permission string                 `json:"permission,omitempty"`
	Resource   string                 `json:"resource,omitempty"`
	Action     string                 `json:"action,omitempty"`
	Result     bool                   `json:"result"`
	Reason     string                 `json:"reason,omitempty"`
	Context    map[string]interface{} `json:"context,omitempty"`
	RequestID  string                 `json:"request_id,omitempty"`
	SessionID  string                 `json:"session_id,omitempty"`
	IPAddress  string                 `json:"ip_address,omitempty"`
	UserAgent  string                 `json:"user_agent,omitempty"`
}

// LogPermissionCheck 记录权限检查日志
func (a *AuditLogger) LogPermissionCheck(ctx context.Context, userID, permission string, result bool, reason string) {
	entry := AuditLogEntry{
		Timestamp:  time.Now(),
		EventType:  "permission_check",
		UserID:     userID,
		Permission: permission,
		Result:     result,
		Reason:     reason,
		Context:    a.extractContextInfo(ctx),
	}

	a.logEntry(entry)
}

// LogPermissionDenied 记录权限拒绝日志
func (a *AuditLogger) LogPermissionDenied(ctx context.Context, userID, permission, resource, action, reason string) {
	entry := AuditLogEntry{
		Timestamp:  time.Now(),
		EventType:  "permission_denied",
		UserID:     userID,
		Permission: permission,
		Resource:   resource,
		Action:     action,
		Result:     false,
		Reason:     reason,
		Context:    a.extractContextInfo(ctx),
	}

	a.logEntry(entry)
}

// LogAPIAccessDenied 记录API访问拒绝日志
func (a *AuditLogger) LogAPIAccessDenied(ctx context.Context, userID, resource, action, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "api_access_denied",
		UserID:    userID,
		Resource:  resource,
		Action:    action,
		Result:    false,
		Reason:    reason,
		Context:   a.extractContextInfo(ctx),
	}

	a.logEntry(entry)
}

// LogRoleAssignment 记录角色分配日志
func (a *AuditLogger) LogRoleAssignment(ctx context.Context, userID, roleID, assignedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "role_assignment",
		UserID:    userID,
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"role_id":     roleID,
			"assigned_by": assignedBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogRoleRemoval 记录角色移除日志
func (a *AuditLogger) LogRoleRemoval(ctx context.Context, userID, roleID, removedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "role_removal",
		UserID:    userID,
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"role_id":    roleID,
			"removed_by": removedBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogPermissionAssignment 记录权限分配日志
func (a *AuditLogger) LogPermissionAssignment(ctx context.Context, roleID, permissionID, assignedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "permission_assignment",
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"role_id":       roleID,
			"permission_id": permissionID,
			"assigned_by":   assignedBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogPermissionRemoval 记录权限移除日志
func (a *AuditLogger) LogPermissionRemoval(ctx context.Context, roleID, permissionID, removedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "permission_removal",
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"role_id":       roleID,
			"permission_id": permissionID,
			"removed_by":    removedBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogCacheOperation 记录缓存操作日志
func (a *AuditLogger) LogCacheOperation(ctx context.Context, operation, key string, success bool, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "cache_operation",
		Result:    success,
		Reason:    reason,
		Context: map[string]interface{}{
			"operation": operation,
			"cache_key": key,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogSecurityEvent 记录安全事件日志
func (a *AuditLogger) LogSecurityEvent(ctx context.Context, eventType, userID, description string, severity string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "security_event",
		UserID:    userID,
		Reason:    description,
		Context: map[string]interface{}{
			"security_event_type": eventType,
			"severity":            severity,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// logEntry 记录审计日志条目
func (a *AuditLogger) logEntry(entry AuditLogEntry) {
	// 创建审计日志对象
	auditLog := &application.AuditLog{
		ID:         uuid.New().String(),
		EventType:  entry.EventType,
		UserID:     entry.UserID,
		Permission: entry.Permission,
		Resource:   entry.Resource,
		Action:     entry.Action,
		Result:     entry.Result,
		Reason:     entry.Reason,
		Context:    entry.Context,
		RequestID:  entry.RequestID,
		SessionID:  entry.SessionID,
		IPAddress:  entry.IPAddress,
		UserAgent:  entry.UserAgent,
		Timestamp:  entry.Timestamp,
	}

	// 保存到数据库（如果有审计仓储）
	if a.auditRepository != nil {
		ctx := context.Background()
		if err := a.auditRepository.SaveAuditLog(ctx, auditLog); err != nil {
			a.logger.Error("Failed to save audit log to database",
				logging.NewField("error", err.Error()),
				logging.NewField("audit_log_id", auditLog.ID))
		}
	}

	// 将审计日志条目序列化为JSON用于日志记录
	data, err := json.Marshal(entry)
	if err != nil {
		a.logger.Error("Failed to marshal audit log entry",
			logging.NewField("error", err.Error()))
		return
	}

	// 根据结果和事件类型选择日志级别
	switch entry.EventType {
	case "permission_denied", "api_access_denied":
		a.logger.Warn("RBAC Audit",
			logging.NewField("audit_log", string(data)))
	case "security_event":
		if severity, ok := entry.Context["severity"].(string); ok && severity == "high" {
			a.logger.Error("RBAC Security Event",
				logging.NewField("audit_log", string(data)))
		} else {
			a.logger.Warn("RBAC Security Event",
				logging.NewField("audit_log", string(data)))
		}
	default:
		a.logger.Info("RBAC Audit",
			logging.NewField("audit_log", string(data)))
	}
}

// extractContextInfo 从上下文中提取信息
func (a *AuditLogger) extractContextInfo(ctx context.Context) map[string]interface{} {
	contextInfo := make(map[string]interface{})

	// 尝试从上下文中提取常见的信息
	if requestID := ctx.Value("request_id"); requestID != nil {
		contextInfo["request_id"] = requestID
	}

	if sessionID := ctx.Value("session_id"); sessionID != nil {
		contextInfo["session_id"] = sessionID
	}

	if ipAddress := ctx.Value("ip_address"); ipAddress != nil {
		contextInfo["ip_address"] = ipAddress
	}

	if userAgent := ctx.Value("user_agent"); userAgent != nil {
		contextInfo["user_agent"] = userAgent
	}

	if traceID := ctx.Value("trace_id"); traceID != nil {
		contextInfo["trace_id"] = traceID
	}

	if spanID := ctx.Value("span_id"); spanID != nil {
		contextInfo["span_id"] = spanID
	}

	return contextInfo
}

// SetContextValue 设置上下文值（辅助方法）
func SetContextValue(ctx context.Context, key, value string) context.Context {
	return context.WithValue(ctx, key, value)
}

// GetContextValue 获取上下文值（辅助方法）
func GetContextValue(ctx context.Context, key string) string {
	if value := ctx.Value(key); value != nil {
		if str, ok := value.(string); ok {
			return str
		}
	}
	return ""
}

// LogPermissionGroupCreation 记录权限组创建日志
func (a *AuditLogger) LogPermissionGroupCreation(ctx context.Context, groupID, createdBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "permission_group_creation",
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"permission_group_id": groupID,
			"created_by":          createdBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogPermissionGroupUpdate 记录权限组更新日志
func (a *AuditLogger) LogPermissionGroupUpdate(ctx context.Context, groupID, updatedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "permission_group_update",
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"permission_group_id": groupID,
			"updated_by":          updatedBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogPermissionGroupDeletion 记录权限组删除日志
func (a *AuditLogger) LogPermissionGroupDeletion(ctx context.Context, groupID, deletedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "permission_group_deletion",
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"permission_group_id": groupID,
			"deleted_by":          deletedBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogUserPermissionGroupAssignment 记录用户权限组分配日志
func (a *AuditLogger) LogUserPermissionGroupAssignment(ctx context.Context, userID, groupID, assignedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "user_permission_group_assignment",
		UserID:    userID,
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"permission_group_id": groupID,
			"assigned_by":         assignedBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogUserPermissionGroupRemoval 记录用户权限组移除日志
func (a *AuditLogger) LogUserPermissionGroupRemoval(ctx context.Context, userID, groupID, removedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "user_permission_group_removal",
		UserID:    userID,
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"permission_group_id": groupID,
			"removed_by":          removedBy,
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}

// LogBatchUserPermissionGroupAssignment 记录批量用户权限组分配日志
func (a *AuditLogger) LogBatchUserPermissionGroupAssignment(ctx context.Context, userIDs []string, groupID, assignedBy, reason string) {
	entry := AuditLogEntry{
		Timestamp: time.Now(),
		EventType: "batch_user_permission_group_assignment",
		Result:    true,
		Reason:    reason,
		Context: map[string]interface{}{
			"permission_group_id": groupID,
			"assigned_by":         assignedBy,
			"user_ids":            userIDs,
			"user_count":          len(userIDs),
		},
	}

	// 合并上下文信息
	contextInfo := a.extractContextInfo(ctx)
	for k, v := range contextInfo {
		entry.Context[k] = v
	}

	a.logEntry(entry)
}
