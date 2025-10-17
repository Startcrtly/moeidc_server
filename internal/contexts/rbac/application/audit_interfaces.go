package application

import (
	"context"
	"time"
)

// AuditRepository 审计日志仓储接口
type AuditRepository interface {
	SaveAuditLog(ctx context.Context, log *AuditLog) error
	FindAuditLogs(ctx context.Context, filter *AuditLogFilter) ([]*AuditLog, error)
	CountAuditLogs(ctx context.Context, filter *AuditLogFilter) (int64, error)
	DeleteOldAuditLogs(ctx context.Context, before time.Time) (int64, error)
	GetAuditLogStats(ctx context.Context, startTime, endTime time.Time) (*AuditLogStats, error)
}

// AuditLog 审计日志数据传输对象
type AuditLog struct {
	ID         string                 `json:"id"`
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
	Timestamp  time.Time              `json:"timestamp"`
	CreatedAt  time.Time              `json:"created_at"`
}

// AuditLogFilter 审计日志过滤器
type AuditLogFilter struct {
	UserID    string    `json:"user_id,omitempty"`
	EventType string    `json:"event_type,omitempty"`
	Resource  string    `json:"resource,omitempty"`
	Action    string    `json:"action,omitempty"`
	Result    *bool     `json:"result,omitempty"`
	StartTime time.Time `json:"start_time,omitempty"`
	EndTime   time.Time `json:"end_time,omitempty"`
	IPAddress string    `json:"ip_address,omitempty"`
	SessionID string    `json:"session_id,omitempty"`
	OrderBy   string    `json:"order_by,omitempty"`
	Limit     int       `json:"limit,omitempty"`
	Offset    int       `json:"offset,omitempty"`
}

// AuditLogStats 审计日志统计信息
type AuditLogStats struct {
	TotalCount     int64            `json:"total_count"`
	SuccessCount   int64            `json:"success_count"`
	FailureCount   int64            `json:"failure_count"`
	EventTypeStats map[string]int64 `json:"event_type_stats"`
	TopUsers       map[string]int64 `json:"top_users"`
}

// AuditLogger 审计日志接口
type AuditLogger interface {
	// 权限检查日志
	LogPermissionCheck(ctx context.Context, userID, permission string, result bool, reason string)
	LogPermissionDenied(ctx context.Context, userID, permission, resource, action, reason string)
	LogAPIAccessDenied(ctx context.Context, userID, resource, action, reason string)

	// 角色和权限管理日志
	LogRoleAssignment(ctx context.Context, userID, roleID, assignedBy, reason string)
	LogRoleRemoval(ctx context.Context, userID, roleID, removedBy, reason string)
	LogPermissionAssignment(ctx context.Context, roleID, permissionID, assignedBy, reason string)
	LogPermissionRemoval(ctx context.Context, roleID, permissionID, removedBy, reason string)

	// 权限组管理日志
	LogPermissionGroupCreation(ctx context.Context, groupID, createdBy, reason string)
	LogPermissionGroupUpdate(ctx context.Context, groupID, updatedBy, reason string)
	LogPermissionGroupDeletion(ctx context.Context, groupID, deletedBy, reason string)
	LogUserPermissionGroupAssignment(ctx context.Context, userID, groupID, assignedBy, reason string)
	LogUserPermissionGroupRemoval(ctx context.Context, userID, groupID, removedBy, reason string)
	LogBatchUserPermissionGroupAssignment(ctx context.Context, userIDs []string, groupID, assignedBy, reason string)

	// 系统操作日志
	LogCacheOperation(ctx context.Context, operation, key string, success bool, reason string)
	LogSecurityEvent(ctx context.Context, eventType, userID, description string, severity string)
}
