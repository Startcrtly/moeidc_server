package domain

import (
	"context"
	"moeserver/shared/infrastructure/persistence"
	"time"
)

// SessionRepository 会话仓储接口
type SessionRepository interface {
	persistence.Repository[*Session]

	// FindBySessionID 根据会话ID查找会话
	FindBySessionID(ctx context.Context, sessionID string) (*Session, error)

	// FindByUserID 根据用户ID查找所有会话
	FindByUserID(ctx context.Context, userID string) ([]*Session, error)

	// FindActiveByUserID 根据用户ID查找活跃会话
	FindActiveByUserID(ctx context.Context, userID string) ([]*Session, error)

	// DeleteExpiredSessions 删除过期会话
	DeleteExpiredSessions(ctx context.Context) error

	// DeleteByUserID 删除用户的所有会话
	DeleteByUserID(ctx context.Context, userID string) error

	// InvalidateSessionsByUserID 批量使会话失效
	InvalidateSessionsByUserID(ctx context.Context, userID string) error

	// CountActiveSessions 统计活跃会话数量
	CountActiveSessions(ctx context.Context) (int64, error)

	// CountActiveSessionsByUserID 统计用户的活跃会话数量
	CountActiveSessionsByUserID(ctx context.Context, userID string) (int64, error)
}

// TokenBlacklistRepository 令牌黑名单仓储接口
type TokenBlacklistRepository interface {
	// AddToBlacklist 添加令牌到黑名单
	AddToBlacklist(ctx context.Context, tokenHash string, expiresAt time.Time, reason string) error

	// IsBlacklisted 检查令牌是否在黑名单中
	IsBlacklisted(ctx context.Context, tokenHash string) (bool, error)

	// CleanupExpiredEntries 清理过期的黑名单条目
	CleanupExpiredEntries(ctx context.Context) error

	// GetBlacklistEntry 获取黑名单条目
	GetBlacklistEntry(ctx context.Context, tokenHash string) (*TokenBlacklist, error)

	// RemoveFromBlacklist 删除黑名单条目
	RemoveFromBlacklist(ctx context.Context, tokenHash string) error

	// CountBlacklistEntries 统计黑名单条目数量
	CountBlacklistEntries(ctx context.Context) (int64, error)
}

// TwoFactorSessionRepository 双因子认证会话仓储接口
type TwoFactorSessionRepository interface {
	persistence.Repository[*TwoFactorSession]

	// FindBySessionID 根据会话ID查找双因子认证会话
	FindBySessionID(ctx context.Context, sessionID string) (*TwoFactorSession, error)

	// FindByUserID 根据用户ID查找双因子认证会话
	FindByUserID(ctx context.Context, userID string) ([]*TwoFactorSession, error)

	// FindPendingByUserID 根据用户ID查找待验证的双因子认证会话
	FindPendingByUserID(ctx context.Context, userID string) ([]*TwoFactorSession, error)

	// DeleteExpiredSessions 删除过期的双因子认证会话
	DeleteExpiredSessions(ctx context.Context) error

	// DeleteByUserID 删除用户的所有双因子认证会话
	DeleteByUserID(ctx context.Context, userID string) error

	// CountPendingSessions 统计待验证的双因子认证会话数量
	CountPendingSessions(ctx context.Context) (int64, error)

	// CountPendingSessionsByUserID 统计用户待验证的双因子认证会话数量
	CountPendingSessionsByUserID(ctx context.Context, userID string) (int64, error)

	// CleanupExpiredSessions 清理过期会话
	CleanupExpiredSessions(ctx context.Context) error
}
