package persistence

import (
	"context"
	"fmt"
	"sync"
	"time"

	"moeserver/internal/infrastructure/logging"

	"gorm.io/gorm"
)

// RBACAction 审计操作类型
type RBACAction string

const (
	// 权限验证操作
	ActionPermissionCheck   RBACAction = "PERMISSION_CHECK"
	ActionPermissionGranted RBACAction = "PERMISSION_GRANTED"
	ActionPermissionDenied  RBACAction = "PERMISSION_DENIED"

	// 角色管理操作
	ActionRoleCreated     RBACAction = "ROLE_CREATED"
	ActionRoleUpdated     RBACAction = "ROLE_UPDATED"
	ActionRoleDeleted     RBACAction = "ROLE_DELETED"
	ActionRoleActivated   RBACAction = "ROLE_ACTIVATED"
	ActionRoleDeactivated RBACAction = "ROLE_DEACTIVATED"

	// 权限管理操作
	ActionPermissionCreated RBACAction = "PERMISSION_CREATED"
	ActionPermissionUpdated RBACAction = "PERMISSION_UPDATED"
	ActionPermissionDeleted RBACAction = "PERMISSION_DELETED"

	// 角色权限操作
	ActionPermissionAssignedToRole  RBACAction = "PERMISSION_ASSIGNED_TO_ROLE"
	ActionPermissionRemovedFromRole RBACAction = "PERMISSION_REMOVED_FROM_ROLE"

	// 用户角色操作
	ActionRoleAssignedToUser  RBACAction = "ROLE_ASSIGNED_TO_USER"
	ActionRoleRemovedFromUser RBACAction = "ROLE_REMOVED_FROM_USER"
	ActionUserRoleExpired     RBACAction = "USER_ROLE_EXPIRED"

	// 系统操作
	ActionSystemStartup RBACAction = "SYSTEM_STARTUP"
	ActionCacheRefresh  RBACAction = "CACHE_REFRESH"
	ActionDataMigration RBACAction = "DATA_MIGRATION"
)

// RBACAuditLogEntry 审计日志条目
type RBACAuditLogEntry struct {
	ID             string                 `json:"id"`
	UserID         string                 `json:"user_id"`
	Action         RBACAction             `json:"action"`
	Resource       string                 `json:"resource"`
	ResourceID     string                 `json:"resource_id,omitempty"`
	PermissionCode string                 `json:"permission_code,omitempty"`
	Result         AuditResult            `json:"result"`
	Details        map[string]interface{} `json:"details,omitempty"`
	IPAddress      string                 `json:"ip_address,omitempty"`
	UserAgent      string                 `json:"user_agent,omitempty"`
	SessionID      string                 `json:"session_id,omitempty"`
	Timestamp      time.Time              `json:"timestamp"`
	Duration       time.Duration          `json:"duration,omitempty"`
}

// RBACContextInfo 审计上下文信息
type RBACContextInfo struct {
	UserID    string `json:"user_id"`
	SessionID string `json:"session_id"`
	IPAddress string `json:"ip_address"`
	UserAgent string `json:"user_agent"`
}

// RBACPermissionCheckInfo 权限检查信息
type RBACPermissionCheckInfo struct {
	PermissionCode string        `json:"permission_code"`
	Resource       string        `json:"resource"`
	Action         string        `json:"action"`
	Result         bool          `json:"result"`
	Reason         string        `json:"reason,omitempty"`
	Duration       time.Duration `json:"duration"`
}

// RBACRoleOperationInfo 角色操作信息
type RBACRoleOperationInfo struct {
	RoleID     string                 `json:"role_id"`
	RoleName   string                 `json:"role_name"`
	Operation  string                 `json:"operation"`
	OldValues  map[string]interface{} `json:"old_values,omitempty"`
	NewValues  map[string]interface{} `json:"new_values,omitempty"`
	OperatorID string                 `json:"operator_id"`
}

// RBACUserRoleOperationInfo 用户角色操作信息
type RBACUserRoleOperationInfo struct {
	UserID     string     `json:"user_id"`
	RoleID     string     `json:"role_id"`
	RoleName   string     `json:"role_name"`
	Operation  string     `json:"operation"`
	AssignedBy string     `json:"assigned_by,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
}

// RBACPermissionOperationInfo 权限操作信息
type RBACPermissionOperationInfo struct {
	PermissionID   string                 `json:"permission_id"`
	PermissionCode string                 `json:"permission_code"`
	Operation      string                 `json:"operation"`
	OldValues      map[string]interface{} `json:"old_values,omitempty"`
	NewValues      map[string]interface{} `json:"new_values,omitempty"`
	OperatorID     string                 `json:"operator_id"`
}

// RBACAuditLogger RBAC审计日志记录器接口
type RBACAuditLogger interface {
	// 权限验证日志
	LogPermissionCheck(ctx context.Context, contextInfo *RBACContextInfo, checkInfo *RBACPermissionCheckInfo) error
	LogPermissionGranted(ctx context.Context, contextInfo *RBACContextInfo, permissionCode, resource string) error
	LogPermissionDenied(ctx context.Context, contextInfo *RBACContextInfo, permissionCode, resource, reason string) error

	// 角色管理日志
	LogRoleCreated(ctx context.Context, contextInfo *RBACContextInfo, roleInfo *RBACRoleOperationInfo) error
	LogRoleUpdated(ctx context.Context, contextInfo *RBACContextInfo, roleInfo *RBACRoleOperationInfo) error
	LogRoleDeleted(ctx context.Context, contextInfo *RBACContextInfo, roleInfo *RBACRoleOperationInfo) error

	// 权限管理日志
	LogPermissionCreated(ctx context.Context, contextInfo *RBACContextInfo, permInfo *RBACPermissionOperationInfo) error
	LogPermissionUpdated(ctx context.Context, contextInfo *RBACContextInfo, permInfo *RBACPermissionOperationInfo) error
	LogPermissionDeleted(ctx context.Context, contextInfo *RBACContextInfo, permInfo *RBACPermissionOperationInfo) error

	// 用户角色管理日志
	LogRoleAssignedToUser(ctx context.Context, contextInfo *RBACContextInfo, userRoleInfo *RBACUserRoleOperationInfo) error
	LogRoleRemovedFromUser(ctx context.Context, contextInfo *RBACContextInfo, userRoleInfo *RBACUserRoleOperationInfo) error
	LogUserRoleExpired(ctx context.Context, userRoleInfo *RBACUserRoleOperationInfo) error

	// 系统日志
	LogSystemStartup(ctx context.Context) error
	LogCacheRefresh(ctx context.Context, cacheType, reason string) error

	// 查询日志
	FindAuditLogs(ctx context.Context, filter *AuditLogFilter) ([]*RBACAuditLogEntry, error)
	CountAuditLogs(ctx context.Context, filter *AuditLogFilter) (int64, error)

	// 日志清理
	CleanupOldLogs(ctx context.Context, olderThan time.Time) (int64, error)
}

// AuditLogFilter 审计日志过滤器
type AuditLogFilter struct {
	UserID         string      `json:"user_id,omitempty"`
	Action         RBACAction  `json:"action,omitempty"`
	Resource       string      `json:"resource,omitempty"`
	Result         AuditResult `json:"result,omitempty"`
	PermissionCode string      `json:"permission_code,omitempty"`
	IPAddress      string      `json:"ip_address,omitempty"`
	StartTime      *time.Time  `json:"start_time,omitempty"`
	EndTime        *time.Time  `json:"end_time,omitempty"`
	Limit          int         `json:"limit,omitempty"`
	Offset         int         `json:"offset,omitempty"`
}

// GormRBACAuditLogger 基于GORM的RBAC审计日志记录器
type GormRBACAuditLogger struct {
	db     *gorm.DB
	config *AuditLoggerConfig
	logger logging.Logger
	
	// 异步处理相关
	logQueue    chan *RBACAuditLogEntry
	batchBuffer []*PermissionAuditLogModel
	bufferMutex sync.Mutex
	stopCh      chan struct{}
	wg          sync.WaitGroup
	running     bool
	runMutex    sync.RWMutex
	
	// 统计信息
	stats      AsyncProcessorStats
	statsMutex sync.RWMutex
}

// AsyncProcessorStats 异步处理器统计信息
type AsyncProcessorStats struct {
	QueuedLogs     int64 `json:"queued_logs"`
	ProcessedLogs  int64 `json:"processed_logs"`
	FailedLogs     int64 `json:"failed_logs"`
	BatchWrites    int64 `json:"batch_writes"`
	LastFlushTime  time.Time `json:"last_flush_time"`
	QueueSize      int   `json:"queue_size"`
	BufferSize     int   `json:"buffer_size"`
}

// AuditLoggerConfig 审计日志配置
type AuditLoggerConfig struct {
	EnableAsync       bool          `json:"enable_async"`
	BatchSize         int           `json:"batch_size"`
	FlushInterval     time.Duration `json:"flush_interval"`
	RetentionDays     int           `json:"retention_days"`
	EnableCompression bool          `json:"enable_compression"`
	LogLevel          string        `json:"log_level"`
	QueueSize         int           `json:"queue_size"`
	MaxRetries        int           `json:"max_retries"`
	RetryDelay        time.Duration `json:"retry_delay"`
}

// DefaultAuditLoggerConfig 默认审计日志配置
func DefaultAuditLoggerConfig() *AuditLoggerConfig {
	return &AuditLoggerConfig{
		EnableAsync:       true,
		BatchSize:         100,
		FlushInterval:     5 * time.Second,
		RetentionDays:     90,
		EnableCompression: false,
		LogLevel:          "INFO",
		QueueSize:         1000,
		MaxRetries:        3,
		RetryDelay:        1 * time.Second,
	}
}

// NewGormRBACAuditLogger 创建GORM RBAC审计日志记录器
func NewGormRBACAuditLogger(db *gorm.DB, config *AuditLoggerConfig, logger logging.Logger) *GormRBACAuditLogger {
	if config == nil {
		config = DefaultAuditLoggerConfig()
	}

	if logger == nil {
		// 如果没有提供日志记录器，创建一个默认的
		logger = &logging.ConsoleLogger{}
	}

	logger.Info("Initializing RBAC audit logger", 
		logging.NewField("async_enabled", config.EnableAsync),
		logging.NewField("batch_size", config.BatchSize),
		logging.NewField("queue_size", config.QueueSize))

	l := &GormRBACAuditLogger{
		db:          db,
		config:      config,
		logger:      logger,
		logQueue:    make(chan *RBACAuditLogEntry, config.QueueSize),
		batchBuffer: make([]*PermissionAuditLogModel, 0, config.BatchSize),
		stopCh:      make(chan struct{}),
		stats: AsyncProcessorStats{
			LastFlushTime: time.Now(),
		},
	}

	// 如果启用异步模式，启动批量写入协程
	if config.EnableAsync {
		l.startAsyncProcessor()
	}

	return l
}

// LogPermissionCheck 记录权限检查日志
func (l *GormRBACAuditLogger) LogPermissionCheck(ctx context.Context, contextInfo *RBACContextInfo, checkInfo *RBACPermissionCheckInfo) error {
	result := AuditResultGranted
	if !checkInfo.Result {
		result = AuditResultDenied
	}

	entry := &RBACAuditLogEntry{
		ID:             l.generateID(),
		UserID:         contextInfo.UserID,
		Action:         ActionPermissionCheck,
		Resource:       checkInfo.Resource,
		PermissionCode: checkInfo.PermissionCode,
		Result:         result,
		Details: map[string]interface{}{
			"action":   checkInfo.Action,
			"reason":   checkInfo.Reason,
			"duration": checkInfo.Duration.String(),
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
		Duration:  checkInfo.Duration,
	}

	return l.writeAuditLog(ctx, entry)
}

// LogPermissionGranted 记录权限授予日志
func (l *GormRBACAuditLogger) LogPermissionGranted(ctx context.Context, contextInfo *RBACContextInfo, permissionCode, resource string) error {
	entry := &RBACAuditLogEntry{
		ID:             l.generateID(),
		UserID:         contextInfo.UserID,
		Action:         ActionPermissionGranted,
		Resource:       resource,
		PermissionCode: permissionCode,
		Result:         AuditResultGranted,
		IPAddress:      contextInfo.IPAddress,
		UserAgent:      contextInfo.UserAgent,
		SessionID:      contextInfo.SessionID,
		Timestamp:      time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogPermissionDenied 记录权限拒绝日志
func (l *GormRBACAuditLogger) LogPermissionDenied(ctx context.Context, contextInfo *RBACContextInfo, permissionCode, resource, reason string) error {
	entry := &RBACAuditLogEntry{
		ID:             l.generateID(),
		UserID:         contextInfo.UserID,
		Action:         ActionPermissionDenied,
		Resource:       resource,
		PermissionCode: permissionCode,
		Result:         AuditResultDenied,
		Details: map[string]interface{}{
			"reason": reason,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogRoleCreated 记录角色创建日志
func (l *GormRBACAuditLogger) LogRoleCreated(ctx context.Context, contextInfo *RBACContextInfo, roleInfo *RBACRoleOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:         l.generateID(),
		UserID:     contextInfo.UserID,
		Action:     ActionRoleCreated,
		Resource:   "role",
		ResourceID: roleInfo.RoleID,
		Result:     AuditResultGranted,
		Details: map[string]interface{}{
			"role_name":   roleInfo.RoleName,
			"operation":   roleInfo.Operation,
			"new_values":  roleInfo.NewValues,
			"operator_id": roleInfo.OperatorID,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogRoleUpdated 记录角色更新日志
func (l *GormRBACAuditLogger) LogRoleUpdated(ctx context.Context, contextInfo *RBACContextInfo, roleInfo *RBACRoleOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:         l.generateID(),
		UserID:     contextInfo.UserID,
		Action:     ActionRoleUpdated,
		Resource:   "role",
		ResourceID: roleInfo.RoleID,
		Result:     AuditResultGranted,
		Details: map[string]interface{}{
			"role_name":   roleInfo.RoleName,
			"operation":   roleInfo.Operation,
			"old_values":  roleInfo.OldValues,
			"new_values":  roleInfo.NewValues,
			"operator_id": roleInfo.OperatorID,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogRoleDeleted 记录角色删除日志
func (l *GormRBACAuditLogger) LogRoleDeleted(ctx context.Context, contextInfo *RBACContextInfo, roleInfo *RBACRoleOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:         l.generateID(),
		UserID:     contextInfo.UserID,
		Action:     ActionRoleDeleted,
		Resource:   "role",
		ResourceID: roleInfo.RoleID,
		Result:     AuditResultGranted,
		Details: map[string]interface{}{
			"role_name":   roleInfo.RoleName,
			"operation":   roleInfo.Operation,
			"old_values":  roleInfo.OldValues,
			"operator_id": roleInfo.OperatorID,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogPermissionCreated 记录权限创建日志
func (l *GormRBACAuditLogger) LogPermissionCreated(ctx context.Context, contextInfo *RBACContextInfo, permInfo *RBACPermissionOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:             l.generateID(),
		UserID:         contextInfo.UserID,
		Action:         ActionPermissionCreated,
		Resource:       "permission",
		ResourceID:     permInfo.PermissionID,
		PermissionCode: permInfo.PermissionCode,
		Result:         AuditResultGranted,
		Details: map[string]interface{}{
			"operation":   permInfo.Operation,
			"new_values":  permInfo.NewValues,
			"operator_id": permInfo.OperatorID,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogPermissionUpdated 记录权限更新日志
func (l *GormRBACAuditLogger) LogPermissionUpdated(ctx context.Context, contextInfo *RBACContextInfo, permInfo *RBACPermissionOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:             l.generateID(),
		UserID:         contextInfo.UserID,
		Action:         ActionPermissionUpdated,
		Resource:       "permission",
		ResourceID:     permInfo.PermissionID,
		PermissionCode: permInfo.PermissionCode,
		Result:         AuditResultGranted,
		Details: map[string]interface{}{
			"operation":   permInfo.Operation,
			"old_values":  permInfo.OldValues,
			"new_values":  permInfo.NewValues,
			"operator_id": permInfo.OperatorID,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogPermissionDeleted 记录权限删除日志
func (l *GormRBACAuditLogger) LogPermissionDeleted(ctx context.Context, contextInfo *RBACContextInfo, permInfo *RBACPermissionOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:             l.generateID(),
		UserID:         contextInfo.UserID,
		Action:         ActionPermissionDeleted,
		Resource:       "permission",
		ResourceID:     permInfo.PermissionID,
		PermissionCode: permInfo.PermissionCode,
		Result:         AuditResultGranted,
		Details: map[string]interface{}{
			"operation":   permInfo.Operation,
			"old_values":  permInfo.OldValues,
			"operator_id": permInfo.OperatorID,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogRoleAssignedToUser 记录用户角色分配日志
func (l *GormRBACAuditLogger) LogRoleAssignedToUser(ctx context.Context, contextInfo *RBACContextInfo, userRoleInfo *RBACUserRoleOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:         l.generateID(),
		UserID:     contextInfo.UserID,
		Action:     ActionRoleAssignedToUser,
		Resource:   "user_role",
		ResourceID: userRoleInfo.UserID,
		Result:     AuditResultGranted,
		Details: map[string]interface{}{
			"target_user_id": userRoleInfo.UserID,
			"role_id":        userRoleInfo.RoleID,
			"role_name":      userRoleInfo.RoleName,
			"assigned_by":    userRoleInfo.AssignedBy,
			"expires_at":     userRoleInfo.ExpiresAt,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogRoleRemovedFromUser 记录用户角色移除日志
func (l *GormRBACAuditLogger) LogRoleRemovedFromUser(ctx context.Context, contextInfo *RBACContextInfo, userRoleInfo *RBACUserRoleOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:         l.generateID(),
		UserID:     contextInfo.UserID,
		Action:     ActionRoleRemovedFromUser,
		Resource:   "user_role",
		ResourceID: userRoleInfo.UserID,
		Result:     AuditResultGranted,
		Details: map[string]interface{}{
			"target_user_id": userRoleInfo.UserID,
			"role_id":        userRoleInfo.RoleID,
			"role_name":      userRoleInfo.RoleName,
		},
		IPAddress: contextInfo.IPAddress,
		UserAgent: contextInfo.UserAgent,
		SessionID: contextInfo.SessionID,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogUserRoleExpired 记录用户角色过期日志
func (l *GormRBACAuditLogger) LogUserRoleExpired(ctx context.Context, userRoleInfo *RBACUserRoleOperationInfo) error {
	entry := &RBACAuditLogEntry{
		ID:         l.generateID(),
		UserID:     "system",
		Action:     ActionUserRoleExpired,
		Resource:   "user_role",
		ResourceID: userRoleInfo.UserID,
		Result:     AuditResultGranted,
		Details: map[string]interface{}{
			"target_user_id": userRoleInfo.UserID,
			"role_id":        userRoleInfo.RoleID,
			"role_name":      userRoleInfo.RoleName,
			"expires_at":     userRoleInfo.ExpiresAt,
		},
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(context.Background(), entry)
}

// LogSystemStartup 记录系统启动日志
func (l *GormRBACAuditLogger) LogSystemStartup(ctx context.Context) error {
	entry := &RBACAuditLogEntry{
		ID:        l.generateID(),
		UserID:    "system",
		Action:    ActionSystemStartup,
		Resource:  "system",
		Result:    AuditResultGranted,
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// LogCacheRefresh 记录缓存刷新日志
func (l *GormRBACAuditLogger) LogCacheRefresh(ctx context.Context, cacheType, reason string) error {
	entry := &RBACAuditLogEntry{
		ID:       l.generateID(),
		UserID:   "system",
		Action:   ActionCacheRefresh,
		Resource: "cache",
		Result:   AuditResultGranted,
		Details: map[string]interface{}{
			"cache_type": cacheType,
			"reason":     reason,
		},
		Timestamp: time.Now(),
	}

	return l.writeAuditLog(ctx, entry)
}

// FindAuditLogs 查询审计日志
func (l *GormRBACAuditLogger) FindAuditLogs(ctx context.Context, filter *AuditLogFilter) ([]*RBACAuditLogEntry, error) {
	query := l.db.WithContext(ctx).Model(&PermissionAuditLogModel{})

	// 应用过滤条件
	if filter != nil {
		if filter.UserID != "" {
			query = query.Where("user_id = ?", filter.UserID)
		}
		if filter.Action != "" {
			query = query.Where("action = ?", string(filter.Action))
		}
		if filter.Resource != "" {
			query = query.Where("resource = ?", filter.Resource)
		}
		if filter.Result != "" {
			query = query.Where("result = ?", string(filter.Result))
		}
		if filter.PermissionCode != "" {
			query = query.Where("permission_code = ?", filter.PermissionCode)
		}
		if filter.IPAddress != "" {
			query = query.Where("ip_address = ?", filter.IPAddress)
		}
		if filter.StartTime != nil {
			query = query.Where("created_at >= ?", filter.StartTime.UnixMilli())
		}
		if filter.EndTime != nil {
			query = query.Where("created_at <= ?", filter.EndTime.UnixMilli())
		}
		if filter.Limit > 0 {
			query = query.Limit(filter.Limit)
		}
		if filter.Offset > 0 {
			query = query.Offset(filter.Offset)
		}
	}

	var models []PermissionAuditLogModel
	err := query.Order("created_at DESC").Find(&models).Error
	if err != nil {
		return nil, fmt.Errorf("failed to find audit logs: %w", err)
	}

	entries := make([]*RBACAuditLogEntry, len(models))
	for i, model := range models {
		entries[i] = l.modelToAuditLogEntry(&model)
	}

	return entries, nil
}

// CountAuditLogs 统计审计日志数量
func (l *GormRBACAuditLogger) CountAuditLogs(ctx context.Context, filter *AuditLogFilter) (int64, error) {
	query := l.db.WithContext(ctx).Model(&PermissionAuditLogModel{})

	// 应用过滤条件（与FindAuditLogs相同的逻辑）
	if filter != nil {
		if filter.UserID != "" {
			query = query.Where("user_id = ?", filter.UserID)
		}
		if filter.Action != "" {
			query = query.Where("action = ?", string(filter.Action))
		}
		if filter.Resource != "" {
			query = query.Where("resource = ?", filter.Resource)
		}
		if filter.Result != "" {
			query = query.Where("result = ?", string(filter.Result))
		}
		if filter.PermissionCode != "" {
			query = query.Where("permission_code = ?", filter.PermissionCode)
		}
		if filter.IPAddress != "" {
			query = query.Where("ip_address = ?", filter.IPAddress)
		}
		if filter.StartTime != nil {
			query = query.Where("created_at >= ?", filter.StartTime.UnixMilli())
		}
		if filter.EndTime != nil {
			query = query.Where("created_at <= ?", filter.EndTime.UnixMilli())
		}
	}

	var count int64
	err := query.Count(&count).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count audit logs: %w", err)
	}

	return count, nil
}

// CleanupOldLogs 清理旧日志
func (l *GormRBACAuditLogger) CleanupOldLogs(ctx context.Context, olderThan time.Time) (int64, error) {
	result := l.db.WithContext(ctx).Where("created_at < ?", olderThan.UnixMilli()).Delete(&PermissionAuditLogModel{})
	if result.Error != nil {
		return 0, fmt.Errorf("failed to cleanup old logs: %w", result.Error)
	}

	return result.RowsAffected, nil
}

// 私有辅助方法

// generateID 生成审计日志ID
func (l *GormRBACAuditLogger) generateID() string {
	return fmt.Sprintf("audit_%d", time.Now().UnixNano())
}

// writeAuditLog 写入审计日志
func (l *GormRBACAuditLogger) writeAuditLog(ctx context.Context, entry *RBACAuditLogEntry) error {
	if l.config.EnableAsync {
		// 异步写入
		return l.enqueueLog(entry)
	}

	// 同步写入
	model := l.auditLogEntryToModel(entry)
	return l.db.WithContext(ctx).Create(model).Error
}

// enqueueLog 将日志加入队列
func (l *GormRBACAuditLogger) enqueueLog(entry *RBACAuditLogEntry) error {
	l.runMutex.RLock()
	defer l.runMutex.RUnlock()
	
	if !l.running {
		return fmt.Errorf("async processor is not running")
	}

	select {
	case l.logQueue <- entry:
		l.updateStats(func(stats *AsyncProcessorStats) {
			stats.QueuedLogs++
			stats.QueueSize = len(l.logQueue)
		})
		return nil
	default:
		// 队列满了，记录失败
		l.updateStats(func(stats *AsyncProcessorStats) {
			stats.FailedLogs++
		})
		return fmt.Errorf("audit log queue is full")
	}
}

// startAsyncProcessor 启动异步处理器
func (l *GormRBACAuditLogger) startAsyncProcessor() {
	l.runMutex.Lock()
	defer l.runMutex.Unlock()
	
	if l.running {
		return
	}
	
	l.running = true
	l.wg.Add(2)
	
	// 启动日志处理协程
	go l.processLogQueue()
	
	// 启动定时刷新协程
	go l.periodicFlush()
}

// stopAsyncProcessor 停止异步处理器
func (l *GormRBACAuditLogger) stopAsyncProcessor() {
	l.runMutex.Lock()
	defer l.runMutex.Unlock()
	
	if !l.running {
		return
	}
	
	l.running = false
	close(l.stopCh)
	
	// 等待所有协程结束
	l.wg.Wait()
	
	// 刷新剩余的缓冲区
	l.flushBuffer()
}

// processLogQueue 处理日志队列
func (l *GormRBACAuditLogger) processLogQueue() {
	defer l.wg.Done()
	
	for {
		select {
		case entry, ok := <-l.logQueue:
			if !ok {
				// 队列已关闭
				return
			}
			l.addToBuffer(entry)
			
		case <-l.stopCh:
			// 处理剩余的日志
			for {
				select {
				case entry := <-l.logQueue:
					l.addToBuffer(entry)
				default:
					return
				}
			}
		}
	}
}

// periodicFlush 定期刷新缓冲区
func (l *GormRBACAuditLogger) periodicFlush() {
	defer l.wg.Done()
	
	ticker := time.NewTicker(l.config.FlushInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			l.flushBuffer()
			
		case <-l.stopCh:
			return
		}
	}
}

// addToBuffer 添加日志到缓冲区
func (l *GormRBACAuditLogger) addToBuffer(entry *RBACAuditLogEntry) {
	l.bufferMutex.Lock()
	defer l.bufferMutex.Unlock()
	
	model := l.auditLogEntryToModel(entry)
	l.batchBuffer = append(l.batchBuffer, model)
	
	l.updateStats(func(stats *AsyncProcessorStats) {
		stats.BufferSize = len(l.batchBuffer)
		stats.QueueSize = len(l.logQueue)
	})
	
	// 如果缓冲区满了，立即刷新
	if len(l.batchBuffer) >= l.config.BatchSize {
		l.flushBufferUnsafe()
	}
}

// flushBuffer 刷新缓冲区（线程安全）
func (l *GormRBACAuditLogger) flushBuffer() {
	l.bufferMutex.Lock()
	defer l.bufferMutex.Unlock()
	
	l.flushBufferUnsafe()
}

// flushBufferUnsafe 刷新缓冲区（非线程安全，需要在锁内调用）
func (l *GormRBACAuditLogger) flushBufferUnsafe() {
	if len(l.batchBuffer) == 0 {
		return
	}
	
	// 复制缓冲区数据
	batch := make([]*PermissionAuditLogModel, len(l.batchBuffer))
	copy(batch, l.batchBuffer)
	
	// 清空缓冲区
	l.batchBuffer = l.batchBuffer[:0]
	
	// 异步写入数据库
	go l.writeBatchWithRetry(batch)
	
	l.updateStats(func(stats *AsyncProcessorStats) {
		stats.LastFlushTime = time.Now()
		stats.BufferSize = 0
	})
}

// writeBatchWithRetry 批量写入数据库（带重试）
func (l *GormRBACAuditLogger) writeBatchWithRetry(batch []*PermissionAuditLogModel) {
	var err error
	
	for attempt := 0; attempt <= l.config.MaxRetries; attempt++ {
		err = l.writeBatch(batch)
		if err == nil {
			// 写入成功
			l.updateStats(func(stats *AsyncProcessorStats) {
				stats.ProcessedLogs += int64(len(batch))
				stats.BatchWrites++
			})
			return
		}
		
		// 如果不是最后一次尝试，等待后重试
		if attempt < l.config.MaxRetries {
			time.Sleep(l.config.RetryDelay * time.Duration(attempt+1))
		}
	}
	
	// 所有重试都失败了
	l.updateStats(func(stats *AsyncProcessorStats) {
		stats.FailedLogs += int64(len(batch))
	})
	
	// 使用日志记录器记录错误信息
	errorMsg := "unknown error"
	if err != nil {
		errorMsg = err.Error()
	}
	
	l.logger.Error("Failed to write audit log batch after retries",
		logging.NewField("attempts", l.config.MaxRetries+1),
		logging.NewField("batch_size", len(batch)),
		logging.NewField("error", errorMsg))
}

// writeBatch 批量写入数据库
func (l *GormRBACAuditLogger) writeBatch(batch []*PermissionAuditLogModel) error {
	if len(batch) == 0 {
		return nil
	}
	
	// 使用事务批量插入
	return l.db.Transaction(func(tx *gorm.DB) error {
		return tx.CreateInBatches(batch, len(batch)).Error
	})
}

// updateStats 更新统计信息
func (l *GormRBACAuditLogger) updateStats(updater func(*AsyncProcessorStats)) {
	l.statsMutex.Lock()
	defer l.statsMutex.Unlock()
	
	updater(&l.stats)
}

// GetStats 获取统计信息
func (l *GormRBACAuditLogger) GetStats() AsyncProcessorStats {
	l.statsMutex.RLock()
	defer l.statsMutex.RUnlock()
	
	// 返回副本
	stats := l.stats
	stats.QueueSize = len(l.logQueue)
	
	l.bufferMutex.Lock()
	stats.BufferSize = len(l.batchBuffer)
	l.bufferMutex.Unlock()
	
	return stats
}

// Shutdown 优雅关闭
func (l *GormRBACAuditLogger) Shutdown(ctx context.Context) error {
	if !l.config.EnableAsync {
		return nil
	}
	
	// 停止接收新的日志
	l.runMutex.Lock()
	if l.running {
		l.running = false
	}
	l.runMutex.Unlock()
	
	// 等待处理完成或超时
	done := make(chan struct{})
	go func() {
		l.stopAsyncProcessor()
		close(done)
	}()
	
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// auditLogEntryToModel 将审计日志条目转换为数据模型
func (l *GormRBACAuditLogger) auditLogEntryToModel(entry *RBACAuditLogEntry) *PermissionAuditLogModel {
	model := &PermissionAuditLogModel{
		ID:             entry.ID,
		UserID:         entry.UserID,
		Action:         string(entry.Action),
		Resource:       entry.Resource,
		PermissionCode: entry.PermissionCode,
		Result:         string(entry.Result),
		IPAddress:      entry.IPAddress,
		UserAgent:      entry.UserAgent,
		CreatedAt:      entry.Timestamp.UnixMilli(),
	}

	return model
}

// modelToAuditLogEntry 将数据模型转换为审计日志条目
func (l *GormRBACAuditLogger) modelToAuditLogEntry(model *PermissionAuditLogModel) *RBACAuditLogEntry {
	return &RBACAuditLogEntry{
		ID:             model.ID,
		UserID:         model.UserID,
		Action:         RBACAction(model.Action),
		Resource:       model.Resource,
		PermissionCode: model.PermissionCode,
		Result:         AuditResult(model.Result),
		IPAddress:      model.IPAddress,
		UserAgent:      model.UserAgent,
		Timestamp:      time.UnixMilli(model.CreatedAt),
	}
}
