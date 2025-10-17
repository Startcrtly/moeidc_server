package domain

import (
	"context"
	"time"
)

// AuditService 审计服务接口
type AuditService interface {
	// LogIdentityVerificationSubmitted 记录实名认证提交日志
	LogIdentityVerificationSubmitted(ctx context.Context, event IdentityVerificationSubmittedAuditEvent) error

	// LogIdentityVerificationVerified 记录实名认证通过日志
	LogIdentityVerificationVerified(ctx context.Context, event IdentityVerificationVerifiedAuditEvent) error

	// LogIdentityVerificationRejected 记录实名认证拒绝日志
	LogIdentityVerificationRejected(ctx context.Context, event IdentityVerificationRejectedAuditEvent) error

	// LogIdentityVerificationExpired 记录实名认证过期日志
	LogIdentityVerificationExpired(ctx context.Context, event IdentityVerificationExpiredAuditEvent) error

	// LogIdentityVerificationResubmitted 记录实名认证重新提交日志
	LogIdentityVerificationResubmitted(ctx context.Context, event IdentityVerificationResubmittedAuditEvent) error

	// LogIdentityDataAccess 记录实名数据访问日志
	LogIdentityDataAccess(ctx context.Context, event IdentityDataAccessAuditEvent) error

	// LogSensitiveOperation 记录敏感操作日志
	LogSensitiveOperation(ctx context.Context, event SensitiveOperationAuditEvent) error

	// QueryAuditLogs 查询审计日志
	QueryAuditLogs(ctx context.Context, query AuditLogQuery) ([]*AuditLog, error)

	// GetAuditStatistics 获取审计统计信息
	GetAuditStatistics(ctx context.Context, query AuditStatisticsQuery) (*AuditStatistics, error)
}

// IdentityVerificationSubmittedAuditEvent 实名认证提交审计事件
type IdentityVerificationSubmittedAuditEvent struct {
	VerificationID string
	UserID         string
	IPAddress      string
	UserAgent      string
	SubmittedAt    time.Time
	Details        map[string]interface{}
}

// IdentityVerificationVerifiedAuditEvent 实名认证通过审计事件
type IdentityVerificationVerifiedAuditEvent struct {
	VerificationID string
	UserID         string
	VerifierID     string
	IPAddress      string
	UserAgent      string
	VerifiedAt     time.Time
	Details        map[string]interface{}
}

// IdentityVerificationRejectedAuditEvent 实名认证拒绝审计事件
type IdentityVerificationRejectedAuditEvent struct {
	VerificationID  string
	UserID          string
	VerifierID      string
	RejectionReason string
	IPAddress       string
	UserAgent       string
	RejectedAt      time.Time
	Details         map[string]interface{}
}

// IdentityVerificationExpiredAuditEvent 实名认证过期审计事件
type IdentityVerificationExpiredAuditEvent struct {
	VerificationID string
	UserID         string
	ExpiredAt      time.Time
	Details        map[string]interface{}
}

// IdentityVerificationResubmittedAuditEvent 实名认证重新提交审计事件
type IdentityVerificationResubmittedAuditEvent struct {
	VerificationID string
	UserID         string
	IPAddress      string
	UserAgent      string
	ResubmittedAt  time.Time
	Details        map[string]interface{}
}

// IdentityDataAccessAuditEvent 实名数据访问审计事件
type IdentityDataAccessAuditEvent struct {
	VerificationID string
	UserID         string
	AccessorID     string
	AccessorType   string // admin, super_admin, system
	AccessType     string // view_full, view_masked, decrypt, search
	IPAddress      string
	UserAgent      string
	AccessedAt     time.Time
	Details        map[string]interface{}
}

// SensitiveOperationAuditEvent 敏感操作审计事件
type SensitiveOperationAuditEvent struct {
	OperationType  string // key_rotation, data_export, bulk_operation, etc.
	OperatorID     string
	OperatorType   string
	TargetResource string
	IPAddress      string
	UserAgent      string
	OperatedAt     time.Time
	Success        bool
	ErrorMessage   string
	Details        map[string]interface{}
}

// AuditLogQuery 审计日志查询条件
type AuditLogQuery struct {
	VerificationID string
	UserID         string
	ActorID        string
	ActorType      string
	Action         string
	EventType      string
	StartTime      *time.Time
	EndTime        *time.Time
	IPAddress      string
	Offset         int
	Limit          int
	OrderBy        string // timestamp_desc, timestamp_asc
}

// AuditStatisticsQuery 审计统计查询条件
type AuditStatisticsQuery struct {
	StartTime *time.Time
	EndTime   *time.Time
	GroupBy   string // action, actor_type, event_type, hour, day, month
}

// AuditStatistics 审计统计信息
type AuditStatistics struct {
	TotalEvents         int64            `json:"total_events"`
	EventsByType        map[string]int64 `json:"events_by_type"`
	EventsByAction      map[string]int64 `json:"events_by_action"`
	EventsByActorType   map[string]int64 `json:"events_by_actor_type"`
	EventsByTimeRange   map[string]int64 `json:"events_by_time_range"`
	TopActors           []ActorStatistic `json:"top_actors"`
	SensitiveOperations int64            `json:"sensitive_operations"`
	FailedOperations    int64            `json:"failed_operations"`
	UniqueUsers         int64            `json:"unique_users"`
	UniqueIPAddresses   int64            `json:"unique_ip_addresses"`
}

// ActorStatistic 操作者统计信息
type ActorStatistic struct {
	ActorID    string `json:"actor_id"`
	ActorType  string `json:"actor_type"`
	EventCount int64  `json:"event_count"`
}

// AuditLog 审计日志
type AuditLog struct {
	ID        string                 `json:"id"`
	EventType string                 `json:"event_type"`
	ActorID   string                 `json:"actor_id"`
	ActorType string                 `json:"actor_type"`
	TargetID  string                 `json:"target_id"`
	Action    string                 `json:"action"`
	Details   map[string]interface{} `json:"details"`
	IPAddress string                 `json:"ip_address"`
	UserAgent string                 `json:"user_agent"`
	Timestamp time.Time              `json:"timestamp"`
	Success   bool                   `json:"success"`
	Sensitive bool                   `json:"sensitive"`
}

// AuditEvent 审计事件（用于传递数据）
type AuditEvent struct {
	EventType   string                 `json:"event_type"`
	ActorID     string                 `json:"actor_id"`
	ActorType   string                 `json:"actor_type"`
	TargetID    string                 `json:"target_id"`
	Action      string                 `json:"action"`
	AccessLevel string                 `json:"access_level,omitempty"`
	Details     map[string]interface{} `json:"details"`
	IPAddress   string                 `json:"ip_address"`
	UserAgent   string                 `json:"user_agent"`
	Timestamp   time.Time              `json:"timestamp"`
}
