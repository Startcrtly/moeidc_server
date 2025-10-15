package domain

import (
	"context"
	"time"

	"moeserver/shared/infrastructure"
)

// SessionRepository 会话仓储接口
type SessionRepository interface {
	infrastructure.Repository[*Session]
	
	// 根据会话ID查找会话
	FindBySessionID(ctx context.Context, sessionID string) (*Session, error)
	
	// 根据用户ID查找所有会话
	FindByUserID(ctx context.Context, userID string) ([]*Session, error)
	
	// 根据用户ID查找活跃会话
	FindActiveByUserID(ctx context.Context, userID string) ([]*Session, error)
	
	// 删除过期会话
	DeleteExpiredSessions(ctx context.Context) error
	
	// 删除用户的所有会话
	DeleteByUserID(ctx context.Context, userID string) error
	
	// 批量使会话失效
	InvalidateSessionsByUserID(ctx context.Context, userID string) error
	
	// 统计活跃会话数量
	CountActiveSessions(ctx context.Context) (int64, error)
	
	// 统计用户的活跃会话数量
	CountActiveSessionsByUserID(ctx context.Context, userID string) (int64, error)
}

// TokenBlacklistRepository 令牌黑名单仓储接口
type TokenBlacklistRepository interface {
	// 添加令牌到黑名单
	AddToBlacklist(ctx context.Context, tokenHash string, expiresAt time.Time, reason string) error
	
	// 检查令牌是否在黑名单中
	IsBlacklisted(ctx context.Context, tokenHash string) (bool, error)
	
	// 清理过期的黑名单条目
	CleanupExpiredEntries(ctx context.Context) error
	
	// 获取黑名单条目
	GetBlacklistEntry(ctx context.Context, tokenHash string) (*TokenBlacklist, error)
	
	// 删除黑名单条目
	RemoveFromBlacklist(ctx context.Context, tokenHash string) error
	
	// 统计黑名单条目数量
	CountBlacklistEntries(ctx context.Context) (int64, error)
}