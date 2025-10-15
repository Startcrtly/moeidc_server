package infrastructure

import (
	"context"
	"fmt"
	"time"

	"moeserver/contexts/auth/domain"
	"moeserver/shared/infrastructure"
)

// TokenBlacklistRepository 令牌黑名单仓储实现
type TokenBlacklistRepository struct {
	cache infrastructure.Cache
}

// NewTokenBlacklistRepository 创建令牌黑名单仓储
func NewTokenBlacklistRepository(cache infrastructure.Cache) *TokenBlacklistRepository {
	return &TokenBlacklistRepository{
		cache: cache,
	}
}

// 确保TokenBlacklistRepository实现了domain.TokenBlacklistRepository接口
var _ domain.TokenBlacklistRepository = (*TokenBlacklistRepository)(nil)

// AddToBlacklist 添加令牌到黑名单
func (r *TokenBlacklistRepository) AddToBlacklist(ctx context.Context, tokenHash string, expiresAt time.Time, reason string) error {
	if tokenHash == "" {
		return fmt.Errorf("token hash cannot be empty")
	}

	// 创建黑名单条目
	blacklistEntry, err := domain.NewTokenBlacklist(tokenHash, expiresAt, reason)
	if err != nil {
		return fmt.Errorf("failed to create blacklist entry: %w", err)
	}

	// 计算TTL
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		// 如果已经过期，不需要添加到黑名单
		return nil
	}

	// 使用令牌哈希作为键
	key := r.getBlacklistKey(tokenHash)
	
	// 存储到缓存中
	if err := r.cache.Set(ctx, key, blacklistEntry, ttl); err != nil {
		return fmt.Errorf("failed to add token to blacklist: %w", err)
	}

	return nil
}

// IsBlacklisted 检查令牌是否在黑名单中
func (r *TokenBlacklistRepository) IsBlacklisted(ctx context.Context, tokenHash string) (bool, error) {
	if tokenHash == "" {
		return false, fmt.Errorf("token hash cannot be empty")
	}

	key := r.getBlacklistKey(tokenHash)
	
	// 检查缓存中是否存在
	exists, err := r.cache.Exists(ctx, key)
	if err != nil {
		return false, fmt.Errorf("failed to check token blacklist: %w", err)
	}

	return exists, nil
}

// CleanupExpiredEntries 清理过期的黑名单条目
func (r *TokenBlacklistRepository) CleanupExpiredEntries(ctx context.Context) error {
	// 由于使用了TTL，过期的条目会自动被清理
	// 这里可以实现额外的清理逻辑，比如统计清理的数量
	return nil
}

// GetBlacklistEntry 获取黑名单条目
func (r *TokenBlacklistRepository) GetBlacklistEntry(ctx context.Context, tokenHash string) (*domain.TokenBlacklist, error) {
	if tokenHash == "" {
		return nil, fmt.Errorf("token hash cannot be empty")
	}

	key := r.getBlacklistKey(tokenHash)
	
	// 从缓存中获取
	value, err := r.cache.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed to get blacklist entry: %w", err)
	}

	// 类型断言
	blacklistEntry, ok := value.(*domain.TokenBlacklist)
	if !ok {
		return nil, fmt.Errorf("invalid blacklist entry type")
	}

	return blacklistEntry, nil
}

// RemoveFromBlacklist 删除黑名单条目
func (r *TokenBlacklistRepository) RemoveFromBlacklist(ctx context.Context, tokenHash string) error {
	if tokenHash == "" {
		return fmt.Errorf("token hash cannot be empty")
	}

	key := r.getBlacklistKey(tokenHash)
	
	if err := r.cache.Delete(ctx, key); err != nil {
		return fmt.Errorf("failed to remove token from blacklist: %w", err)
	}

	return nil
}

// CountBlacklistEntries 统计黑名单条目数量
func (r *TokenBlacklistRepository) CountBlacklistEntries(ctx context.Context) (int64, error) {
	// 获取所有黑名单键
	pattern := r.getBlacklistKey("*")
	keys, err := r.cache.Keys(ctx, pattern)
	if err != nil {
		return 0, fmt.Errorf("failed to count blacklist entries: %w", err)
	}

	return int64(len(keys)), nil
}

// getBlacklistKey 获取黑名单缓存键
func (r *TokenBlacklistRepository) getBlacklistKey(tokenHash string) string {
	return fmt.Sprintf("auth:blacklist:%s", tokenHash)
}