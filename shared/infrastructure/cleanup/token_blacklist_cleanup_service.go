package cleanup

import (
	"context"
	"fmt"
	"sync"
	"time"

	authDomain "moeserver/internal/contexts/auth/domain"
	sharedCache "moeserver/shared/infrastructure/cache"
	sharedLogging "moeserver/shared/infrastructure/logging"
)

// TokenBlacklistCleanupService 令牌黑名单清理服务
type TokenBlacklistCleanupService struct {
	repository   authDomain.TokenBlacklistRepository
	cacheManager sharedCache.TokenBlacklistCacheManager
	logger       sharedLogging.Logger
	config       CleanupConfig

	// 运行状态控制
	running  bool
	stopChan chan struct{}
	mu       sync.RWMutex

	// 统计信息
	stats      CleanupStats
	statsMutex sync.RWMutex
}

// CleanupConfig 清理服务配置
type CleanupConfig struct {
	// 是否启用清理服务
	Enabled bool `json:"enabled" yaml:"enabled"`

	// 清理间隔
	Interval time.Duration `json:"interval" yaml:"interval"`

	// 批处理大小
	BatchSize int `json:"batch_size" yaml:"batch_size"`

	// 最大执行时间
	MaxDuration time.Duration `json:"max_duration" yaml:"max_duration"`

	// 并发清理数量
	ConcurrentWorkers int `json:"concurrent_workers" yaml:"concurrent_workers"`

	// 清理后是否同步缓存
	SyncCacheAfterCleanup bool `json:"sync_cache_after_cleanup" yaml:"sync_cache_after_cleanup"`

	// 清理失败重试次数
	MaxRetries int `json:"max_retries" yaml:"max_retries"`

	// 重试间隔
	RetryInterval time.Duration `json:"retry_interval" yaml:"retry_interval"`
}

// CleanupStats 清理统计信息
type CleanupStats struct {
	// 总清理次数
	TotalCleanups int64 `json:"total_cleanups"`

	// 成功清理次数
	SuccessfulCleanups int64 `json:"successful_cleanups"`

	// 失败清理次数
	FailedCleanups int64 `json:"failed_cleanups"`

	// 总清理记录数
	TotalRecordsCleaned int64 `json:"total_records_cleaned"`

	// 最后清理时间
	LastCleanupTime time.Time `json:"last_cleanup_time"`

	// 最后清理耗时
	LastCleanupDuration time.Duration `json:"last_cleanup_duration"`

	// 平均清理耗时
	AvgCleanupDuration time.Duration `json:"avg_cleanup_duration"`

	// 最后清理的记录数
	LastCleanupRecords int64 `json:"last_cleanup_records"`

	// 清理错误信息
	LastError string `json:"last_error,omitempty"`

	// 缓存同步统计
	CacheSyncCount  int64 `json:"cache_sync_count"`
	CacheSyncErrors int64 `json:"cache_sync_errors"`
}

// CleanupResult 清理结果
type CleanupResult struct {
	// 清理的记录数
	RecordsCleaned int64 `json:"records_cleaned"`

	// 清理耗时
	Duration time.Duration `json:"duration"`

	// 是否成功
	Success bool `json:"success"`

	// 错误信息
	Error error `json:"error,omitempty"`

	// 缓存同步结果
	CacheSyncSuccess bool  `json:"cache_sync_success"`
	CacheSyncError   error `json:"cache_sync_error,omitempty"`
}

// NewTokenBlacklistCleanupService 创建令牌黑名单清理服务
func NewTokenBlacklistCleanupService(
	repository authDomain.TokenBlacklistRepository,
	cacheManager sharedCache.TokenBlacklistCacheManager,
	logger sharedLogging.Logger,
	config CleanupConfig,
) *TokenBlacklistCleanupService {
	// 设置默认配置
	if config.Interval == 0 {
		config.Interval = 1 * time.Hour
	}
	if config.BatchSize == 0 {
		config.BatchSize = 1000
	}
	if config.MaxDuration == 0 {
		config.MaxDuration = 10 * time.Minute
	}
	if config.ConcurrentWorkers == 0 {
		config.ConcurrentWorkers = 1
	}
	if config.MaxRetries == 0 {
		config.MaxRetries = 3
	}
	if config.RetryInterval == 0 {
		config.RetryInterval = 30 * time.Second
	}

	return &TokenBlacklistCleanupService{
		repository:   repository,
		cacheManager: cacheManager,
		logger:       logger,
		config:       config,
		stopChan:     make(chan struct{}),
		stats:        CleanupStats{},
	}
}

// CleanupExpiredEntries 清理过期记录（核心清理逻辑）
func (s *TokenBlacklistCleanupService) CleanupExpiredEntries(ctx context.Context) (*CleanupResult, error) {
	if !s.config.Enabled {
		s.logger.Debug("Cleanup service is disabled, skipping cleanup")
		return &CleanupResult{Success: true}, nil
	}

	startTime := time.Now()
	s.logger.Info("Starting token blacklist cleanup",
		sharedLogging.NewField("batch_size", s.config.BatchSize),
		sharedLogging.NewField("max_duration", s.config.MaxDuration),
		sharedLogging.NewField("timestamp", startTime.UTC()),
	)

	// 创建带超时的上下文
	cleanupCtx, cancel := context.WithTimeout(ctx, s.config.MaxDuration)
	defer cancel()

	var totalRecordsCleaned int64
	var cleanupError error

	// 执行批量清理
	for attempt := 0; attempt <= s.config.MaxRetries; attempt++ {
		if attempt > 0 {
			s.logger.Warn("Retrying cleanup operation",
				sharedLogging.NewField("attempt", attempt),
				sharedLogging.NewField("max_retries", s.config.MaxRetries),
				sharedLogging.NewField("retry_interval", s.config.RetryInterval),
			)

			// 等待重试间隔
			select {
			case <-time.After(s.config.RetryInterval):
				// 继续重试
			case <-cleanupCtx.Done():
				cleanupError = cleanupCtx.Err()
				goto cleanup_done
			}
		}

		// 执行清理操作
		recordsCleaned, err := s.performBatchCleanup(cleanupCtx)
		if err == nil {
			totalRecordsCleaned = recordsCleaned
			cleanupError = nil
			break
		}

		cleanupError = err
		s.logger.Error("Cleanup attempt failed",
			sharedLogging.NewField("attempt", attempt+1),
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)

		// 如果是上下文取消，不再重试
		if cleanupCtx.Err() != nil {
			cleanupError = cleanupCtx.Err()
			break
		}
	}

cleanup_done:
	duration := time.Since(startTime)
	success := cleanupError == nil

	// 更新统计信息
	s.updateCleanupStats(totalRecordsCleaned, duration, success, cleanupError)

	result := &CleanupResult{
		RecordsCleaned: totalRecordsCleaned,
		Duration:       duration,
		Success:        success,
		Error:          cleanupError,
	}

	// 如果清理成功且配置了缓存同步，则同步缓存
	if success && s.config.SyncCacheAfterCleanup && s.cacheManager != nil {
		s.logger.Info("Syncing cache after cleanup",
			sharedLogging.NewField("records_cleaned", totalRecordsCleaned),
		)

		cacheSyncErr := s.syncCacheAfterCleanup(ctx)
		result.CacheSyncSuccess = cacheSyncErr == nil
		result.CacheSyncError = cacheSyncErr

		s.updateCacheSyncStats(cacheSyncErr == nil)
	}

	// 记录清理结果
	if success {
		s.logger.Info("Token blacklist cleanup completed successfully",
			sharedLogging.NewField("records_cleaned", totalRecordsCleaned),
			sharedLogging.NewField("duration", duration),
			sharedLogging.NewField("cache_sync_success", result.CacheSyncSuccess),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
	} else {
		s.logger.Error("Token blacklist cleanup failed",
			sharedLogging.NewField("error", cleanupError.Error()),
			sharedLogging.NewField("duration", duration),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
	}

	return result, cleanupError
}

// performBatchCleanup 执行批量清理操作
func (s *TokenBlacklistCleanupService) performBatchCleanup(ctx context.Context) (int64, error) {
	var totalRecordsCleaned int64
	var cleanedTokenHashes []string

	// 使用增强的批量清理方法（支持返回清理的token hashes）
	if enhancedRepo, ok := s.repository.(interface {
		CleanupExpiredEntriesBatchWithHashes(ctx context.Context, batchSize int) (int64, []string, error)
		GetExpiredEntriesCount(ctx context.Context) (int64, error)
	}); ok {
		// 先获取过期记录数量用于统计
		expiredCount, err := enhancedRepo.GetExpiredEntriesCount(ctx)
		if err != nil {
			s.logger.Warn("Failed to get expired entries count",
				sharedLogging.NewField("error", err.Error()),
			)
		} else {
			s.logger.Info("Found expired entries to cleanup",
				sharedLogging.NewField("expired_count", expiredCount),
			)
		}

		// 执行增强的批量清理，获取清理的token hashes
		recordsCleaned, hashes, err := enhancedRepo.CleanupExpiredEntriesBatchWithHashes(ctx, s.config.BatchSize)
		if err != nil {
			return 0, fmt.Errorf("enhanced batch cleanup failed: %w", err)
		}

		totalRecordsCleaned = recordsCleaned
		cleanedTokenHashes = hashes

		// 执行增量缓存同步
		if len(cleanedTokenHashes) > 0 {
			if syncErr := s.PerformIncrementalCacheSync(ctx, cleanedTokenHashes); syncErr != nil {
				s.logger.Warn("Incremental cache sync failed after cleanup",
					sharedLogging.NewField("cleaned_tokens_count", len(cleanedTokenHashes)),
					sharedLogging.NewField("sync_error", syncErr.Error()),
				)
				// 缓存同步失败不影响清理操作的成功
			}
		}

	} else if batchRepo, ok := s.repository.(interface {
		CleanupExpiredEntriesBatch(ctx context.Context, batchSize int) error
		GetExpiredEntriesCount(ctx context.Context) (int64, error)
	}); ok {
		// 回退到标准批量清理方法
		expiredCount, err := batchRepo.GetExpiredEntriesCount(ctx)
		if err != nil {
			s.logger.Warn("Failed to get expired entries count",
				sharedLogging.NewField("error", err.Error()),
			)
		} else {
			s.logger.Info("Found expired entries to cleanup",
				sharedLogging.NewField("expired_count", expiredCount),
			)
		}

		// 执行批量清理
		err = batchRepo.CleanupExpiredEntriesBatch(ctx, s.config.BatchSize)
		if err != nil {
			return 0, fmt.Errorf("batch cleanup failed: %w", err)
		}

		totalRecordsCleaned = expiredCount

		// 由于无法获取具体的token hashes，执行全量缓存同步
		if s.config.SyncCacheAfterCleanup && s.cacheManager != nil {
			if syncErr := s.syncCacheAfterCleanup(ctx); syncErr != nil {
				s.logger.Warn("Full cache sync failed after cleanup",
					sharedLogging.NewField("sync_error", syncErr.Error()),
				)
			}
		}

	} else {
		// 回退到基本清理方法
		err := s.repository.CleanupExpiredEntries(ctx)
		if err != nil {
			return 0, fmt.Errorf("basic cleanup failed: %w", err)
		}

		// 无法准确统计清理的记录数，设为0
		totalRecordsCleaned = 0

		// 执行全量缓存同步
		if s.config.SyncCacheAfterCleanup && s.cacheManager != nil {
			if syncErr := s.syncCacheAfterCleanup(ctx); syncErr != nil {
				s.logger.Warn("Full cache sync failed after basic cleanup",
					sharedLogging.NewField("sync_error", syncErr.Error()),
				)
			}
		}
	}

	return totalRecordsCleaned, nil
}

// syncCacheAfterCleanup 清理后同步缓存
func (s *TokenBlacklistCleanupService) syncCacheAfterCleanup(ctx context.Context) error {
	if s.cacheManager == nil {
		return nil
	}

	// 使缓存失效，强制重新加载
	if err := s.cacheManager.InvalidateCache(ctx); err != nil {
		s.logger.Error("Failed to invalidate cache after cleanup",
			sharedLogging.NewField("error", err.Error()),
		)
		return fmt.Errorf("cache invalidation failed: %w", err)
	}

	// 可选：重新预热缓存
	if err := s.cacheManager.WarmupCache(ctx); err != nil {
		s.logger.Warn("Failed to warmup cache after cleanup",
			sharedLogging.NewField("error", err.Error()),
		)
		// 预热失败不算致命错误，继续执行
	}

	return nil
}

// updateCleanupStats 更新清理统计信息
func (s *TokenBlacklistCleanupService) updateCleanupStats(recordsCleaned int64, duration time.Duration, success bool, err error) {
	s.statsMutex.Lock()
	defer s.statsMutex.Unlock()

	s.stats.TotalCleanups++
	s.stats.TotalRecordsCleaned += recordsCleaned
	s.stats.LastCleanupTime = time.Now()
	s.stats.LastCleanupDuration = duration
	s.stats.LastCleanupRecords = recordsCleaned

	if success {
		s.stats.SuccessfulCleanups++
		s.stats.LastError = ""
	} else {
		s.stats.FailedCleanups++
		if err != nil {
			s.stats.LastError = err.Error()
		}
	}

	// 计算平均清理耗时
	if s.stats.TotalCleanups > 0 {
		totalDuration := time.Duration(s.stats.TotalCleanups) * s.stats.AvgCleanupDuration
		s.stats.AvgCleanupDuration = (totalDuration + duration) / time.Duration(s.stats.TotalCleanups)
	}
}

// updateCacheSyncStats 更新缓存同步统计信息
func (s *TokenBlacklistCleanupService) updateCacheSyncStats(success bool) {
	s.statsMutex.Lock()
	defer s.statsMutex.Unlock()

	s.stats.CacheSyncCount++
	if !success {
		s.stats.CacheSyncErrors++
	}
}

// GetStats 获取清理统计信息
func (s *TokenBlacklistCleanupService) GetStats() CleanupStats {
	s.statsMutex.RLock()
	defer s.statsMutex.RUnlock()

	// 返回统计信息的副本
	return s.stats
}

// ResetStats 重置统计信息
func (s *TokenBlacklistCleanupService) ResetStats() {
	s.statsMutex.Lock()
	defer s.statsMutex.Unlock()

	s.stats = CleanupStats{}
}

// IsRunning 检查服务是否正在运行
func (s *TokenBlacklistCleanupService) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// GetConfig 获取配置信息
func (s *TokenBlacklistCleanupService) GetConfig() CleanupConfig {
	return s.config
}

// UpdateConfig 更新配置信息
func (s *TokenBlacklistCleanupService) UpdateConfig(config CleanupConfig) {
	s.config = config
	s.logger.Info("Cleanup service configuration updated",
		sharedLogging.NewField("enabled", config.Enabled),
		sharedLogging.NewField("interval", config.Interval),
		sharedLogging.NewField("batch_size", config.BatchSize),
		sharedLogging.NewField("max_duration", config.MaxDuration),
	)
}

// Start 启动清理服务（定时调度）
func (s *TokenBlacklistCleanupService) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return fmt.Errorf("cleanup service is already running")
	}

	if !s.config.Enabled {
		s.logger.Info("Cleanup service is disabled, not starting")
		return nil
	}

	s.running = true
	s.stopChan = make(chan struct{})

	s.logger.Info("Starting token blacklist cleanup service",
		sharedLogging.NewField("interval", s.config.Interval),
		sharedLogging.NewField("batch_size", s.config.BatchSize),
		sharedLogging.NewField("max_duration", s.config.MaxDuration),
		sharedLogging.NewField("timestamp", time.Now().UTC()),
	)

	// 启动定时清理协程
	go s.scheduledCleanupLoop(ctx)

	return nil
}

// Stop 停止清理服务
func (s *TokenBlacklistCleanupService) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return fmt.Errorf("cleanup service is not running")
	}

	s.logger.Info("Stopping token blacklist cleanup service")

	// 发送停止信号
	close(s.stopChan)
	s.running = false

	s.logger.Info("Token blacklist cleanup service stopped")
	return nil
}

// scheduledCleanupLoop 定时清理循环
func (s *TokenBlacklistCleanupService) scheduledCleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(s.config.Interval)
	defer ticker.Stop()

	s.logger.Info("Scheduled cleanup loop started",
		sharedLogging.NewField("interval", s.config.Interval),
	)

	// 立即执行一次清理（可选）
	s.performScheduledCleanup(ctx)

	for {
		select {
		case <-ticker.C:
			s.performScheduledCleanup(ctx)
		case <-s.stopChan:
			s.logger.Info("Scheduled cleanup loop stopped")
			return
		case <-ctx.Done():
			s.logger.Info("Scheduled cleanup loop cancelled due to context cancellation")
			return
		}
	}
}

// performScheduledCleanup 执行定时清理
func (s *TokenBlacklistCleanupService) performScheduledCleanup(ctx context.Context) {
	s.logger.Debug("Performing scheduled cleanup")

	result, err := s.CleanupExpiredEntries(ctx)
	if err != nil {
		s.logger.Error("Scheduled cleanup failed",
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return
	}

	// 记录清理结果
	s.logger.Info("Scheduled cleanup completed",
		sharedLogging.NewField("records_cleaned", result.RecordsCleaned),
		sharedLogging.NewField("duration", result.Duration),
		sharedLogging.NewField("cache_sync_success", result.CacheSyncSuccess),
		sharedLogging.NewField("timestamp", time.Now().UTC()),
	)
}

// TriggerManualCleanup 手动触发清理操作
func (s *TokenBlacklistCleanupService) TriggerManualCleanup(ctx context.Context) (*CleanupResult, error) {
	s.logger.Info("Manual cleanup triggered",
		sharedLogging.NewField("timestamp", time.Now().UTC()),
	)

	result, err := s.CleanupExpiredEntries(ctx)
	if err != nil {
		s.logger.Error("Manual cleanup failed",
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return result, err
	}

	s.logger.Info("Manual cleanup completed successfully",
		sharedLogging.NewField("records_cleaned", result.RecordsCleaned),
		sharedLogging.NewField("duration", result.Duration),
		sharedLogging.NewField("cache_sync_success", result.CacheSyncSuccess),
		sharedLogging.NewField("timestamp", time.Now().UTC()),
	)

	return result, nil
}

// Restart 重启清理服务
func (s *TokenBlacklistCleanupService) Restart(ctx context.Context) error {
	s.logger.Info("Restarting cleanup service")

	// 先停止服务
	if err := s.Stop(); err != nil && !s.isNotRunningError(err) {
		return fmt.Errorf("failed to stop cleanup service: %w", err)
	}

	// 等待一小段时间确保完全停止
	time.Sleep(100 * time.Millisecond)

	// 重新启动服务
	if err := s.Start(ctx); err != nil {
		return fmt.Errorf("failed to start cleanup service: %w", err)
	}

	return nil
}

// isNotRunningError 检查是否是"服务未运行"错误
func (s *TokenBlacklistCleanupService) isNotRunningError(err error) bool {
	return err != nil && err.Error() == "cleanup service is not running"
}

// HealthCheck 健康检查
func (s *TokenBlacklistCleanupService) HealthCheck(ctx context.Context) error {
	// 检查服务状态
	if !s.config.Enabled {
		return nil // 服务被禁用，认为是健康的
	}

	// 检查仓储连接
	if healthChecker, ok := s.repository.(interface {
		HealthCheck(ctx context.Context) error
	}); ok {
		if err := healthChecker.HealthCheck(ctx); err != nil {
			return fmt.Errorf("repository health check failed: %w", err)
		}
	}

	// 检查缓存管理器连接
	if s.cacheManager != nil {
		if err := s.cacheManager.HealthCheck(ctx); err != nil {
			return fmt.Errorf("cache manager health check failed: %w", err)
		}
	}

	// 检查最近的清理是否成功
	stats := s.GetStats()
	if stats.TotalCleanups > 0 {
		// 如果最近的清理失败，且失败时间在合理范围内，认为不健康
		if stats.LastError != "" && time.Since(stats.LastCleanupTime) < s.config.Interval*2 {
			return fmt.Errorf("recent cleanup failed: %s", stats.LastError)
		}
	}

	return nil
}

// GetServiceInfo 获取服务信息
func (s *TokenBlacklistCleanupService) GetServiceInfo() map[string]interface{} {
	stats := s.GetStats()

	return map[string]interface{}{
		"service_name":       "TokenBlacklistCleanupService",
		"enabled":            s.config.Enabled,
		"running":            s.IsRunning(),
		"interval":           s.config.Interval.String(),
		"batch_size":         s.config.BatchSize,
		"max_duration":       s.config.MaxDuration.String(),
		"total_cleanups":     stats.TotalCleanups,
		"success_rate":       s.calculateSuccessRate(stats),
		"last_cleanup":       stats.LastCleanupTime,
		"last_duration":      stats.LastCleanupDuration.String(),
		"avg_duration":       stats.AvgCleanupDuration.String(),
		"cache_sync_enabled": s.config.SyncCacheAfterCleanup,
	}
}

// calculateSuccessRate 计算成功率
func (s *TokenBlacklistCleanupService) calculateSuccessRate(stats CleanupStats) float64 {
	if stats.TotalCleanups == 0 {
		return 0.0
	}
	return float64(stats.SuccessfulCleanups) / float64(stats.TotalCleanups) * 100.0
}

// SetInterval 动态设置清理间隔
func (s *TokenBlacklistCleanupService) SetInterval(interval time.Duration) error {
	if interval <= 0 {
		return fmt.Errorf("interval must be positive")
	}

	s.config.Interval = interval
	s.logger.Info("Cleanup interval updated",
		sharedLogging.NewField("new_interval", interval),
	)

	// 如果服务正在运行，需要重启以应用新的间隔
	if s.IsRunning() {
		s.logger.Info("Restarting service to apply new interval")
		return s.Restart(context.Background())
	}

	return nil
}

// SetBatchSize 动态设置批处理大小
func (s *TokenBlacklistCleanupService) SetBatchSize(batchSize int) error {
	if batchSize <= 0 {
		return fmt.Errorf("batch size must be positive")
	}

	s.config.BatchSize = batchSize
	s.logger.Info("Cleanup batch size updated",
		sharedLogging.NewField("new_batch_size", batchSize),
	)

	return nil
}

// EnableService 启用服务
func (s *TokenBlacklistCleanupService) EnableService(ctx context.Context) error {
	if s.config.Enabled {
		return nil // 已经启用
	}

	s.config.Enabled = true
	s.logger.Info("Cleanup service enabled")

	// 如果服务未运行，启动它
	if !s.IsRunning() {
		return s.Start(ctx)
	}

	return nil
}

// DisableService 禁用服务
func (s *TokenBlacklistCleanupService) DisableService() error {
	if !s.config.Enabled {
		return nil // 已经禁用
	}

	s.config.Enabled = false
	s.logger.Info("Cleanup service disabled")

	// 如果服务正在运行，停止它
	if s.IsRunning() {
		return s.Stop()
	}

	return nil
}

// BatchInvalidateCache 批量使缓存失效
func (s *TokenBlacklistCleanupService) BatchInvalidateCache(ctx context.Context, tokenHashes []string) error {
	if s.cacheManager == nil || len(tokenHashes) == 0 {
		return nil
	}

	s.logger.Debug("Batch invalidating cache entries",
		sharedLogging.NewField("count", len(tokenHashes)),
	)

	// 检查缓存管理器是否支持批量失效
	if batchInvalidator, ok := s.cacheManager.(interface {
		InvalidateCacheByPattern(ctx context.Context, pattern string) error
	}); ok {
		// 使用模式匹配批量失效（如果支持）
		return batchInvalidator.InvalidateCacheByPattern(ctx, "blacklist:token:*")
	}

	// 回退到逐个失效
	for _, tokenHash := range tokenHashes {
		if err := s.cacheManager.RemoveFromBlacklist(ctx, tokenHash); err != nil {
			s.logger.Warn("Failed to invalidate cache entry",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("error", err.Error()),
			)
			// 继续处理其他条目，不因单个失败而中断
		}
	}

	return nil
}

// SyncCacheWithDatabase 同步缓存与数据库
func (s *TokenBlacklistCleanupService) SyncCacheWithDatabase(ctx context.Context) error {
	if s.cacheManager == nil {
		return nil
	}

	s.logger.Info("Starting cache synchronization with database")

	// 检查仓储是否支持缓存同步
	if syncRepo, ok := s.repository.(interface {
		SyncCacheWithDatabase(ctx context.Context) (*CacheSyncResult, error)
	}); ok {
		result, err := syncRepo.SyncCacheWithDatabase(ctx)
		if err != nil {
			s.logger.Error("Cache synchronization failed",
				sharedLogging.NewField("error", err.Error()),
			)
			return fmt.Errorf("cache sync failed: %w", err)
		}

		s.logger.Info("Cache synchronization completed",
			sharedLogging.NewField("success", result.Success),
			sharedLogging.NewField("synced_entries", result.SyncedEntries),
			sharedLogging.NewField("removed_entries", result.RemovedEntries),
		)

		return nil
	}

	// 回退到基本同步策略：清空缓存并重新预热
	if err := s.cacheManager.InvalidateCache(ctx); err != nil {
		return fmt.Errorf("cache invalidation failed: %w", err)
	}

	if err := s.cacheManager.WarmupCache(ctx); err != nil {
		s.logger.Warn("Cache warmup failed after sync",
			sharedLogging.NewField("error", err.Error()),
		)
		// 预热失败不算致命错误
	}

	return nil
}

// ValidateCacheConsistency 验证缓存一致性
func (s *TokenBlacklistCleanupService) ValidateCacheConsistency(ctx context.Context) (*CacheConsistencyReport, error) {
	if s.cacheManager == nil {
		return &CacheConsistencyReport{
			Consistent: true,
			Message:    "No cache manager configured",
		}, nil
	}

	s.logger.Debug("Validating cache consistency")

	// 检查仓储是否支持一致性验证
	if validator, ok := s.repository.(interface {
		ValidateCacheConsistency(ctx context.Context, sampleSize int) (*CacheConsistencyReport, error)
	}); ok {
		report, err := validator.ValidateCacheConsistency(ctx, 100) // 采样100个条目
		if err != nil {
			return nil, fmt.Errorf("cache consistency validation failed: %w", err)
		}

		s.logger.Info("Cache consistency validation completed",
			sharedLogging.NewField("consistent", report.Consistent),
			sharedLogging.NewField("checked_entries", report.CheckedEntries),
			sharedLogging.NewField("inconsistent_entries", report.InconsistentEntries),
			sharedLogging.NewField("consistency_rate", report.ConsistencyRate),
		)

		return report, nil
	}

	// 基本一致性检查：验证缓存管理器健康状态
	if err := s.cacheManager.HealthCheck(ctx); err != nil {
		return &CacheConsistencyReport{
			Consistent: false,
			Message:    fmt.Sprintf("Cache health check failed: %v", err),
		}, nil
	}

	return &CacheConsistencyReport{
		Consistent: true,
		Message:    "Basic health check passed",
	}, nil
}

// PerformIncrementalCacheSync 执行增量缓存同步
func (s *TokenBlacklistCleanupService) PerformIncrementalCacheSync(ctx context.Context, cleanedTokenHashes []string) error {
	if s.cacheManager == nil || len(cleanedTokenHashes) == 0 {
		return nil
	}

	s.logger.Info("Performing incremental cache sync",
		sharedLogging.NewField("cleaned_tokens_count", len(cleanedTokenHashes)),
	)

	// 批量从缓存中移除已清理的令牌
	if err := s.BatchInvalidateCache(ctx, cleanedTokenHashes); err != nil {
		s.logger.Error("Failed to invalidate cleaned tokens from cache",
			sharedLogging.NewField("error", err.Error()),
		)
		return fmt.Errorf("incremental cache sync failed: %w", err)
	}

	// 可选：同步缓存层以确保一致性
	if syncManager, ok := s.cacheManager.(interface {
		SyncCacheLayers(ctx context.Context) error
	}); ok {
		if err := syncManager.SyncCacheLayers(ctx); err != nil {
			s.logger.Warn("Failed to sync cache layers",
				sharedLogging.NewField("error", err.Error()),
			)
			// 层同步失败不算致命错误
		}
	}

	s.logger.Info("Incremental cache sync completed successfully")
	return nil
}

// MonitorCacheHealth 监控缓存健康状态
func (s *TokenBlacklistCleanupService) MonitorCacheHealth(ctx context.Context) (*CacheHealthReport, error) {
	if s.cacheManager == nil {
		return &CacheHealthReport{
			Healthy: true,
			Message: "No cache manager configured",
		}, nil
	}

	// 执行缓存健康检查
	if err := s.cacheManager.HealthCheck(ctx); err != nil {
		return &CacheHealthReport{
			Healthy: false,
			Message: fmt.Sprintf("Cache health check failed: %v", err),
			Error:   err,
		}, nil
	}

	// 获取缓存统计信息
	stats := s.cacheManager.GetStats()

	// 检查缓存命中率
	hitRateThreshold := 0.8 // 80%
	if stats.OverallHitRate < hitRateThreshold {
		return &CacheHealthReport{
			Healthy: false,
			Message: fmt.Sprintf("Cache hit rate too low: %.2f%% (threshold: %.2f%%)",
				stats.OverallHitRate*100, hitRateThreshold*100),
			Stats: &stats,
		}, nil
	}

	// 检查响应时间
	responseTimeThreshold := 100 * time.Millisecond
	if stats.P95ResponseTime > responseTimeThreshold {
		return &CacheHealthReport{
			Healthy: false,
			Message: fmt.Sprintf("Cache response time too high: %v (threshold: %v)",
				stats.P95ResponseTime, responseTimeThreshold),
			Stats: &stats,
		}, nil
	}

	return &CacheHealthReport{
		Healthy: true,
		Message: "Cache is healthy",
		Stats:   &stats,
	}, nil
}

// CacheConsistencyReport 缓存一致性报告
type CacheConsistencyReport struct {
	Consistent          bool      `json:"consistent"`
	CheckedEntries      int       `json:"checked_entries"`
	InconsistentEntries int       `json:"inconsistent_entries"`
	ConsistencyRate     float64   `json:"consistency_rate"`
	Message             string    `json:"message"`
	Timestamp           time.Time `json:"timestamp"`
}

// CacheHealthReport 缓存健康报告
type CacheHealthReport struct {
	Healthy   bool                                  `json:"healthy"`
	Message   string                                `json:"message"`
	Stats     *sharedCache.TokenBlacklistCacheStats `json:"stats,omitempty"`
	Error     error                                 `json:"error,omitempty"`
	Timestamp time.Time                             `json:"timestamp"`
}

// CacheSyncResult 缓存同步结果
type CacheSyncResult struct {
	Success        bool          `json:"success"`
	SyncedEntries  int64         `json:"synced_entries"`
	RemovedEntries int64         `json:"removed_entries"`
	Duration       time.Duration `json:"duration"`
	Error          error         `json:"error,omitempty"`
	Timestamp      time.Time     `json:"timestamp"`
}

// GetCacheStats 获取缓存统计信息
func (s *TokenBlacklistCleanupService) GetCacheStats() *sharedCache.TokenBlacklistCacheStats {
	if s.cacheManager == nil {
		return nil
	}

	stats := s.cacheManager.GetStats()
	return &stats
}

// GetCacheCoordinationStats 获取缓存协调统计信息
func (s *TokenBlacklistCleanupService) GetCacheCoordinationStats() *sharedCache.CacheCoordinationStats {
	if s.cacheManager == nil {
		return nil
	}

	stats := s.cacheManager.GetCacheCoordinationStats()
	return &stats
}

// DefaultCleanupConfig 默认清理配置
func DefaultCleanupConfig() CleanupConfig {
	return CleanupConfig{
		Enabled:               true,
		Interval:              1 * time.Hour,
		BatchSize:             1000,
		MaxDuration:           10 * time.Minute,
		ConcurrentWorkers:     1,
		SyncCacheAfterCleanup: true,
		MaxRetries:            3,
		RetryInterval:         30 * time.Second,
	}
}

// NewTokenBlacklistCleanupServiceWithDefaults 使用默认配置创建清理服务
func NewTokenBlacklistCleanupServiceWithDefaults(
	repository authDomain.TokenBlacklistRepository,
	cacheManager sharedCache.TokenBlacklistCacheManager,
	logger sharedLogging.Logger,
) *TokenBlacklistCleanupService {
	return NewTokenBlacklistCleanupService(
		repository,
		cacheManager,
		logger,
		DefaultCleanupConfig(),
	)
}

// Close 关闭清理服务并清理资源
func (s *TokenBlacklistCleanupService) Close() error {
	s.logger.Info("Closing token blacklist cleanup service")

	// 停止服务
	if s.IsRunning() {
		if err := s.Stop(); err != nil {
			s.logger.Error("Failed to stop cleanup service during close",
				sharedLogging.NewField("error", err.Error()),
			)
		}
	}

	// 清理资源
	if closer, ok := s.repository.(interface{ Close() error }); ok {
		if err := closer.Close(); err != nil {
			s.logger.Error("Failed to close repository",
				sharedLogging.NewField("error", err.Error()),
			)
		}
	}

	s.logger.Info("Token blacklist cleanup service closed")
	return nil
}
