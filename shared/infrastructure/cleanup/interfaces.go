package cleanup

import (
	"context"
	"time"

	sharedCache "moeserver/shared/infrastructure/cache"
)

// CleanupService 清理服务接口
type CleanupService interface {
	// Start 启动清理服务
	Start(ctx context.Context) error

	// Stop 停止清理服务
	Stop() error

	// IsRunning 检查服务是否正在运行
	IsRunning() bool

	// TriggerManualCleanup 手动触发清理操作
	TriggerManualCleanup(ctx context.Context) (*CleanupResult, error)

	// GetStats 获取清理统计信息
	GetStats() CleanupStats

	// HealthCheck 健康检查
	HealthCheck(ctx context.Context) error

	// Close 关闭服务并清理资源
	Close() error
}

// CacheAwareCleanupService 支持缓存的清理服务接口
type CacheAwareCleanupService interface {
	CleanupService

	// SyncCacheWithDatabase 同步缓存与数据库
	SyncCacheWithDatabase(ctx context.Context) error

	// ValidateCacheConsistency 验证缓存一致性
	ValidateCacheConsistency(ctx context.Context) (*CacheConsistencyReport, error)

	// GetCacheStats 获取缓存统计信息
	GetCacheStats() *sharedCache.TokenBlacklistCacheStats

	// MonitorCacheHealth 监控缓存健康状态
	MonitorCacheHealth(ctx context.Context) (*CacheHealthReport, error)
}

// ConfigurableCleanupService 可配置的清理服务接口
type ConfigurableCleanupService interface {
	CleanupService

	// GetConfig 获取配置信息
	GetConfig() CleanupConfig

	// UpdateConfig 更新配置信息
	UpdateConfig(config CleanupConfig)

	// SetInterval 动态设置清理间隔
	SetInterval(interval time.Duration) error

	// SetBatchSize 动态设置批处理大小
	SetBatchSize(batchSize int) error

	// EnableService 启用服务
	EnableService(ctx context.Context) error

	// DisableService 禁用服务
	DisableService() error
}
