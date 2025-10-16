package totp

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"moeserver/shared/infrastructure/cache"
)

// TOTPCacheImpl TOTP缓存实现
type TOTPCacheImpl struct {
	repository *cache.CacheRepository
	config     *TOTPConfig
}

// NewTOTPCache 创建TOTP缓存实例
func NewTOTPCache(client *redis.Client, config *TOTPConfig) TOTPCache {
	repository := cache.NewCacheRepository(client, "totp")
	return &TOTPCacheImpl{
		repository: repository,
		config:     config,
	}
}

// SetTOTPStatus 设置TOTP状态缓存
func (c *TOTPCacheImpl) SetTOTPStatus(ctx context.Context, userID string, status *TOTPStatus, ttl time.Duration) error {
	key := fmt.Sprintf("%s%s", TOTPStatusCachePrefix, userID)
	
	// 如果没有指定TTL，使用配置中的默认值
	if ttl == 0 {
		ttl = c.config.StatusCacheTTL
	}
	
	return c.repository.SetObject(ctx, key, status, ttl)
}

// GetTOTPStatus 获取TOTP状态缓存
func (c *TOTPCacheImpl) GetTOTPStatus(ctx context.Context, userID string) (*TOTPStatus, error) {
	key := fmt.Sprintf("%s%s", TOTPStatusCachePrefix, userID)
	
	var status TOTPStatus
	err := c.repository.GetObject(ctx, key, &status)
	if err != nil {
		if err == redis.Nil {
			return nil, nil // 缓存未命中，返回nil而不是错误
		}
		return nil, fmt.Errorf("failed to get TOTP status from cache: %w", err)
	}
	
	return &status, nil
}

// DeleteTOTPStatus 删除TOTP状态缓存
func (c *TOTPCacheImpl) DeleteTOTPStatus(ctx context.Context, userID string) error {
	key := fmt.Sprintf("%s%s", TOTPStatusCachePrefix, userID)
	return c.repository.Delete(ctx, key)
}

// SetUsedCode 设置已使用的验证码
func (c *TOTPCacheImpl) SetUsedCode(ctx context.Context, userID, code string, ttl time.Duration) error {
	key := fmt.Sprintf("%s%s:%s", TOTPUsedCodeCachePrefix, userID, code)
	
	// 如果没有指定TTL，使用默认的时间窗口 * 2
	if ttl == 0 {
		ttl = time.Duration(c.config.Period) * time.Second * 2
	}
	
	// 存储使用时间戳
	timestamp := time.Now().Unix()
	return c.repository.Set(ctx, key, timestamp, ttl)
}

// IsCodeUsed 检查验证码是否已被使用
func (c *TOTPCacheImpl) IsCodeUsed(ctx context.Context, userID, code string) (bool, error) {
	key := fmt.Sprintf("%s%s:%s", TOTPUsedCodeCachePrefix, userID, code)
	
	exists, err := c.repository.Exists(ctx, key)
	if err != nil {
		return false, fmt.Errorf("failed to check if code is used: %w", err)
	}
	
	return exists > 0, nil
}

// IncrementAttempts 增加验证尝试次数
func (c *TOTPCacheImpl) IncrementAttempts(ctx context.Context, userID string, ttl time.Duration) (int, error) {
	key := fmt.Sprintf("%s%s", TOTPAttemptCachePrefix, userID)
	
	// 如果没有指定TTL，使用1分钟
	if ttl == 0 {
		ttl = time.Minute
	}
	
	// 使用Redis的INCR命令原子性地增加计数
	client := c.repository.Pipeline()
	incrCmd := client.Incr(ctx, fmt.Sprintf("totp:%s", key))
	expireCmd := client.Expire(ctx, fmt.Sprintf("totp:%s", key), ttl)
	
	_, err := client.Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to increment attempts: %w", err)
	}
	
	count, err := incrCmd.Result()
	if err != nil {
		return 0, fmt.Errorf("failed to get increment result: %w", err)
	}
	
	// 如果是第一次设置，确保设置过期时间
	if count == 1 {
		if err := expireCmd.Err(); err != nil {
			// 如果设置过期时间失败，记录但不返回错误
			// 这样可以避免因为过期时间设置失败而影响主要功能
		}
	}
	
	return int(count), nil
}

// GetAttempts 获取验证尝试次数
func (c *TOTPCacheImpl) GetAttempts(ctx context.Context, userID string) (int, error) {
	key := fmt.Sprintf("%s%s", TOTPAttemptCachePrefix, userID)
	
	value, err := c.repository.Get(ctx, fmt.Sprintf("totp:%s", key))
	if err != nil {
		if err == redis.Nil {
			return 0, nil // 没有记录，返回0
		}
		return 0, fmt.Errorf("failed to get attempts: %w", err)
	}
	
	count, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("failed to parse attempts count: %w", err)
	}
	
	return count, nil
}

// ResetAttempts 重置验证尝试次数
func (c *TOTPCacheImpl) ResetAttempts(ctx context.Context, userID string) error {
	key := fmt.Sprintf("%s%s", TOTPAttemptCachePrefix, userID)
	return c.repository.Delete(ctx, fmt.Sprintf("totp:%s", key))
}

// SetUserLockout 设置用户锁定状态
func (c *TOTPCacheImpl) SetUserLockout(ctx context.Context, userID string, ttl time.Duration) error {
	key := fmt.Sprintf("totp:lockout:%s", userID)
	
	// 如果没有指定TTL，使用配置中的锁定时间
	if ttl == 0 {
		ttl = c.config.LockoutDuration
	}
	
	lockoutInfo := map[string]interface{}{
		"locked_at": time.Now().Unix(),
		"user_id":   userID,
	}
	
	return c.repository.SetObject(ctx, key, lockoutInfo, ttl)
}

// IsUserLockedOut 检查用户是否被锁定
func (c *TOTPCacheImpl) IsUserLockedOut(ctx context.Context, userID string) (bool, error) {
	key := fmt.Sprintf("totp:lockout:%s", userID)
	
	exists, err := c.repository.Exists(ctx, key)
	if err != nil {
		return false, fmt.Errorf("failed to check lockout status: %w", err)
	}
	
	return exists > 0, nil
}

// RemoveUserLockout 移除用户锁定状态
func (c *TOTPCacheImpl) RemoveUserLockout(ctx context.Context, userID string) error {
	key := fmt.Sprintf("totp:lockout:%s", userID)
	return c.repository.Delete(ctx, key)
}

// SetSecretCache 缓存TOTP密钥（加密后的）
func (c *TOTPCacheImpl) SetSecretCache(ctx context.Context, userID string, encryptedSecret string, ttl time.Duration) error {
	key := fmt.Sprintf("%s%s", TOTPSecretCachePrefix, userID)
	
	// 如果没有指定TTL，使用配置中的缓存TTL
	if ttl == 0 {
		ttl = c.config.CacheTTL
	}
	
	secretData := map[string]interface{}{
		"user_id":          userID,
		"encrypted_secret": encryptedSecret,
		"cached_at":        time.Now().Unix(),
	}
	
	return c.repository.SetObject(ctx, key, secretData, ttl)
}

// GetSecretCache 获取缓存的TOTP密钥
func (c *TOTPCacheImpl) GetSecretCache(ctx context.Context, userID string) (string, error) {
	key := fmt.Sprintf("%s%s", TOTPSecretCachePrefix, userID)
	
	var secretData map[string]interface{}
	err := c.repository.GetObject(ctx, key, &secretData)
	if err != nil {
		if err == redis.Nil {
			return "", nil // 缓存未命中
		}
		return "", fmt.Errorf("failed to get secret from cache: %w", err)
	}
	
	encryptedSecret, ok := secretData["encrypted_secret"].(string)
	if !ok {
		return "", fmt.Errorf("invalid secret data in cache")
	}
	
	return encryptedSecret, nil
}

// DeleteSecretCache 删除密钥缓存
func (c *TOTPCacheImpl) DeleteSecretCache(ctx context.Context, userID string) error {
	key := fmt.Sprintf("%s%s", TOTPSecretCachePrefix, userID)
	return c.repository.Delete(ctx, key)
}

// BatchDeleteUserCache 批量删除用户相关的所有缓存
func (c *TOTPCacheImpl) BatchDeleteUserCache(ctx context.Context, userID string) error {
	keys := []string{
		fmt.Sprintf("%s%s", TOTPStatusCachePrefix, userID),
		fmt.Sprintf("%s%s", TOTPSecretCachePrefix, userID),
		fmt.Sprintf("%s%s", TOTPAttemptCachePrefix, userID),
		fmt.Sprintf("totp:lockout:%s", userID),
	}
	
	// 删除所有相关键
	for _, key := range keys {
		if err := c.repository.Delete(ctx, key); err != nil {
			// 记录错误但继续删除其他键
			continue
		}
	}
	
	return nil
}

// GetCacheStats 获取缓存统计信息
func (c *TOTPCacheImpl) GetCacheStats(ctx context.Context) (map[string]interface{}, error) {
	stats := make(map[string]interface{})
	
	// 统计各类型缓存的数量
	prefixes := []string{
		TOTPStatusCachePrefix,
		TOTPSecretCachePrefix,
		TOTPUsedCodeCachePrefix,
		TOTPAttemptCachePrefix,
		"totp:lockout:",
	}
	
	for _, prefix := range prefixes {
		// 这里简化处理，实际生产环境中可能需要更复杂的统计逻辑
		stats[prefix] = 0
	}
	
	return stats, nil
}

// CleanupExpiredCodes 清理过期的验证码缓存
func (c *TOTPCacheImpl) CleanupExpiredCodes(ctx context.Context) error {
	// Redis会自动清理过期的键，这里主要是为了接口完整性
	// 在实际实现中，可以添加一些主动清理逻辑
	return nil
}

// SetRateLimitWindow 设置速率限制窗口
func (c *TOTPCacheImpl) SetRateLimitWindow(ctx context.Context, identifier string, window time.Duration, limit int) error {
	key := fmt.Sprintf("totp:ratelimit:%s", identifier)
	
	rateLimitData := map[string]interface{}{
		"count":      1,
		"limit":      limit,
		"window":     window.Seconds(),
		"created_at": time.Now().Unix(),
	}
	
	return c.repository.SetObject(ctx, key, rateLimitData, window)
}

// CheckRateLimit 检查速率限制
func (c *TOTPCacheImpl) CheckRateLimit(ctx context.Context, identifier string) (bool, int, error) {
	key := fmt.Sprintf("totp:ratelimit:%s", identifier)
	
	var rateLimitData map[string]interface{}
	err := c.repository.GetObject(ctx, key, &rateLimitData)
	if err != nil {
		if err == redis.Nil {
			return false, 0, nil // 没有限制记录
		}
		return false, 0, fmt.Errorf("failed to check rate limit: %w", err)
	}
	
	count, ok := rateLimitData["count"].(float64)
	if !ok {
		return false, 0, fmt.Errorf("invalid rate limit data")
	}
	
	limit, ok := rateLimitData["limit"].(float64)
	if !ok {
		return false, 0, fmt.Errorf("invalid rate limit data")
	}
	
	exceeded := int(count) >= int(limit)
	return exceeded, int(count), nil
}