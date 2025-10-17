package cache

import (
	"context"
	"time"
)

// TokenBlacklistCacheManager 令牌黑名单缓存管理器接口
type TokenBlacklistCacheManager interface {
	// IsBlacklisted 检查令牌是否在黑名单中
	IsBlacklisted(ctx context.Context, tokenHash string) (bool, error)

	// AddToBlacklist 添加令牌到黑名单缓存
	AddToBlacklist(ctx context.Context, tokenHash string, expiresAt time.Time) error

	// RemoveFromBlacklist 从缓存中移除令牌
	RemoveFromBlacklist(ctx context.Context, tokenHash string) error

	// BatchRemoveFromBlacklist 批量从缓存中移除令牌
	BatchRemoveFromBlacklist(ctx context.Context, tokenHashes []string) error

	// WarmupCache 预热缓存
	WarmupCache(ctx context.Context) error

	// WarmupCacheWithData 使用提供的数据预热缓存
	WarmupCacheWithData(ctx context.Context, entries []WarmupEntry) error

	// PopulateCacheFromDB 从数据库查询结果填充缓存
	PopulateCacheFromDB(ctx context.Context, tokenHash string, isBlacklisted bool, expiresAt time.Time) error

	// BatchPopulateCacheFromDB 批量从数据库查询结果填充缓存
	BatchPopulateCacheFromDB(ctx context.Context, entries []WarmupEntry) error

	// SyncCacheLayers 同步缓存层
	SyncCacheLayers(ctx context.Context) error

	// GetStats 获取缓存统计信息
	GetStats() TokenBlacklistCacheStats

	// GetCacheCoordinationStats 获取缓存协调统计信息
	GetCacheCoordinationStats() CacheCoordinationStats

	// InvalidateCache 使缓存失效
	InvalidateCache(ctx context.Context) error

	// HealthCheck 健康检查
	HealthCheck(ctx context.Context) error
}

// TokenBlacklistCacheStats 令牌黑名单缓存统计信息
type TokenBlacklistCacheStats struct {
	// L1缓存统计
	L1Stats L1CacheStats `json:"l1_stats"`

	// L2缓存统计
	L2Stats L2CacheStats `json:"l2_stats"`

	// 整体统计
	TotalRequests  int64   `json:"total_requests"`
	TotalHits      int64   `json:"total_hits"`
	TotalMisses    int64   `json:"total_misses"`
	OverallHitRate float64 `json:"overall_hit_rate"`

	// 性能统计
	AvgResponseTime time.Duration `json:"avg_response_time"`
	P95ResponseTime time.Duration `json:"p95_response_time"`
	P99ResponseTime time.Duration `json:"p99_response_time"`

	// 业务统计
	BlacklistSize int64     `json:"blacklist_size"`
	LastUpdated   time.Time `json:"last_updated"`
}

// L1CacheStats L1缓存统计信息
type L1CacheStats struct {
	Enabled       bool    `json:"enabled"`
	Size          int     `json:"size"`
	MaxSize       int     `json:"max_size"`
	HitCount      int64   `json:"hit_count"`
	MissCount     int64   `json:"miss_count"`
	HitRate       float64 `json:"hit_rate"`
	EvictionCount int64   `json:"eviction_count"`
}

// L2CacheStats L2缓存统计信息
type L2CacheStats struct {
	Enabled        bool           `json:"enabled"`
	Connected      bool           `json:"connected"`
	Size           int64          `json:"size"`
	HitCount       int64          `json:"hit_count"`
	MissCount      int64          `json:"miss_count"`
	HitRate        float64        `json:"hit_rate"`
	ConnectionPool map[string]any `json:"connection_pool"`
}

// TokenBlacklistCacheConfig 令牌黑名单缓存配置
type TokenBlacklistCacheConfig struct {
	// L1缓存配置
	L1Config L1CacheConfig `json:"l1_config" yaml:"l1"`

	// L2缓存配置
	L2Config L2CacheConfig `json:"l2_config" yaml:"l2"`

	// 预热配置
	WarmupConfig WarmupConfig `json:"warmup_config" yaml:"warmup"`

	// 监控配置
	MonitoringConfig MonitoringConfig `json:"monitoring_config" yaml:"monitoring"`
}

// L1CacheConfig L1内存缓存配置
type L1CacheConfig struct {
	Enabled         bool          `json:"enabled" yaml:"enabled"`
	MaxSize         int           `json:"max_size" yaml:"max_size"`
	TTL             time.Duration `json:"ttl" yaml:"ttl"`
	CleanupInterval time.Duration `json:"cleanup_interval" yaml:"cleanup_interval"`
}

// L2CacheConfig L2 DragonflyDB缓存配置
type L2CacheConfig struct {
	Enabled   bool          `json:"enabled" yaml:"enabled"`
	KeyPrefix string        `json:"key_prefix" yaml:"key_prefix"`
	TTL       time.Duration `json:"ttl" yaml:"ttl"`
	BatchSize int           `json:"batch_size" yaml:"batch_size"`
}

// WarmupConfig 缓存预热配置
type WarmupConfig struct {
	Enabled    bool `json:"enabled" yaml:"enabled"`
	BatchSize  int  `json:"batch_size" yaml:"batch_size"`
	MaxRecords int  `json:"max_records" yaml:"max_records"`
}

// MonitoringConfig 监控配置
type MonitoringConfig struct {
	Enabled         bool            `json:"enabled" yaml:"enabled"`
	MetricsInterval time.Duration   `json:"metrics_interval" yaml:"metrics_interval"`
	AlertThresholds AlertThresholds `json:"alert_thresholds" yaml:"alert_thresholds"`
}

// AlertThresholds 告警阈值配置
type AlertThresholds struct {
	CacheHitRate    float64       `json:"cache_hit_rate" yaml:"cache_hit_rate"`
	ResponseTimeP95 time.Duration `json:"response_time_p95" yaml:"response_time_p95"`
	ErrorRate       float64       `json:"error_rate" yaml:"error_rate"`
}

// WarmupEntry 预热条目
type WarmupEntry struct {
	TokenHash     string    `json:"token_hash"`
	IsBlacklisted bool      `json:"is_blacklisted"`
	ExpiresAt     time.Time `json:"expires_at"`
	Reason        string    `json:"reason"`
}

// CacheCoordinationStats 缓存协调统计信息
type CacheCoordinationStats struct {
	L1Stats          L1CacheStats  `json:"l1_stats"`
	L2Stats          L2CacheStats  `json:"l2_stats"`
	OverallHitRate   float64       `json:"overall_hit_rate"`
	AvgResponseTime  time.Duration `json:"avg_response_time"`
	P95ResponseTime  time.Duration `json:"p95_response_time"`
	P99ResponseTime  time.Duration `json:"p99_response_time"`
	TotalRequests    int64         `json:"total_requests"`
	TotalHits        int64         `json:"total_hits"`
	TotalMisses      int64         `json:"total_misses"`
	CacheConsistency float64       `json:"cache_consistency"`
	LastSyncTime     time.Time     `json:"last_sync_time"`
}

// DefaultTokenBlacklistCacheConfig 默认令牌黑名单缓存配置
func DefaultTokenBlacklistCacheConfig() TokenBlacklistCacheConfig {
	return TokenBlacklistCacheConfig{
		L1Config: L1CacheConfig{
			Enabled:         true,
			MaxSize:         10000,
			TTL:             5 * time.Minute,
			CleanupInterval: 1 * time.Minute,
		},
		L2Config: L2CacheConfig{
			Enabled:   true,
			KeyPrefix: "blacklist:token:",
			TTL:       30 * time.Minute,
			BatchSize: 100,
		},
		WarmupConfig: WarmupConfig{
			Enabled:    true,
			BatchSize:  1000,
			MaxRecords: 50000,
		},
		MonitoringConfig: MonitoringConfig{
			Enabled:         true,
			MetricsInterval: 1 * time.Minute,
			AlertThresholds: AlertThresholds{
				CacheHitRate:    0.8,
				ResponseTimeP95: 100 * time.Millisecond,
				ErrorRate:       0.01,
			},
		},
	}
}
