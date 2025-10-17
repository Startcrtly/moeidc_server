package domain

import (
	"context"
	"moeserver/shared/infrastructure/persistence"
)

// IdentityVerificationRepository 实名认证仓储接口
type IdentityVerificationRepository interface {
	persistence.Repository[*IdentityVerification]

	// FindByUserID 根据用户ID查找实名认证记录
	FindByUserID(ctx context.Context, userID string) (*IdentityVerification, error)

	// FindByStatus 根据状态查找实名认证记录
	FindByStatus(ctx context.Context, status VerificationStatus, offset, limit int) ([]*IdentityVerification, error)

	// FindPendingVerifications 查找待审核的认证记录
	FindPendingVerifications(ctx context.Context, offset, limit int) ([]*IdentityVerification, error)

	// FindByHashedIDNumber 根据身份证号码哈希查找记录（用于去重检查）
	FindByHashedIDNumber(ctx context.Context, hashedIDNumber string) (*IdentityVerification, error)

	// FindByHashedRealName 根据姓名哈希查找记录（用于搜索）
	FindByHashedRealName(ctx context.Context, hashedRealName string, offset, limit int) ([]*IdentityVerification, error)

	// CountByStatus 统计指定状态的认证记录数量
	CountByStatus(ctx context.Context, status VerificationStatus) (int64, error)

	// CountPendingVerifications 统计待审核的认证记录数量
	CountPendingVerifications(ctx context.Context) (int64, error)

	// FindExpiredVerifications 查找过期的认证记录
	FindExpiredVerifications(ctx context.Context, expiredBefore int64, limit int) ([]*IdentityVerification, error)

	// BatchUpdateStatus 批量更新状态
	BatchUpdateStatus(ctx context.Context, ids []string, status VerificationStatus) error

	// ExistsByUserID 检查用户是否已有认证记录
	ExistsByUserID(ctx context.Context, userID string) (bool, error)

	// IsUserVerified 快速检查用户是否已认证（优化查询）
	IsUserVerified(ctx context.Context, userID string) (bool, error)
}

// AuditLogRepository 审计日志仓储接口
type AuditLogRepository interface {
	// SaveAuditLog 保存审计日志
	SaveAuditLog(ctx context.Context, log AuditLog) error

	// FindAuditLogsByVerificationID 根据认证ID查找审计日志
	FindAuditLogsByVerificationID(ctx context.Context, verificationID string, offset, limit int) ([]*AuditLog, error)

	// FindAuditLogsByUserID 根据用户ID查找审计日志
	FindAuditLogsByUserID(ctx context.Context, userID string, offset, limit int) ([]*AuditLog, error)

	// FindAuditLogsByActorID 根据操作者ID查找审计日志
	FindAuditLogsByActorID(ctx context.Context, actorID string, offset, limit int) ([]*AuditLog, error)

	// FindAuditLogsByAction 根据操作类型查找审计日志
	FindAuditLogsByAction(ctx context.Context, action string, offset, limit int) ([]*AuditLog, error)

	// FindAuditLogsByTimeRange 根据时间范围查找审计日志
	FindAuditLogsByTimeRange(ctx context.Context, startTime, endTime int64, offset, limit int) ([]*AuditLog, error)

	// CountAuditLogs 统计审计日志数量
	CountAuditLogs(ctx context.Context) (int64, error)

	// DeleteOldAuditLogs 删除旧的审计日志（数据清理）
	DeleteOldAuditLogs(ctx context.Context, olderThan int64) (int64, error)
}

// AuditLog 审计日志模型
type AuditLog struct {
	ID             string                 `json:"id"`
	EventType      string                 `json:"event_type"`
	VerificationID string                 `json:"verification_id"`
	UserID         string                 `json:"user_id"`
	ActorID        string                 `json:"actor_id"`
	ActorType      string                 `json:"actor_type"` // user, admin, system
	Action         string                 `json:"action"`
	Details        map[string]interface{} `json:"details"`
	IPAddress      string                 `json:"ip_address"`
	UserAgent      string                 `json:"user_agent"`
	Timestamp      int64                  `json:"timestamp"`
	CreatedAt      int64                  `json:"created_at"`
}
