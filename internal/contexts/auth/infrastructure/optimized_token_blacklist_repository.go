package infrastructure

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/auth/domain"
	shareddomain "moeserver/shared/domain"
	sharedCache "moeserver/shared/infrastructure/cache"
	sharedLogging "moeserver/shared/infrastructure/logging"

	"gorm.io/gorm"
)

// OptimizedTokenBlacklistRepository 优化的令牌黑名单仓储实现
// 集成缓存管理器以提升查询性能
type OptimizedTokenBlacklistRepository struct {
	// 嵌入原有仓储实现以复用现有功能
	*TokenBlacklistRepository

	// 缓存管理器
	cacheManager sharedCache.TokenBlacklistCacheManager

	// 性能指标收集器
	metricsCollector *TokenBlacklistMetricsCollector

	// 数据库查询优化器
	queryOptimizer *DatabaseQueryOptimizer
}

// NewOptimizedTokenBlacklistRepository 创建优化的令牌黑名单仓储
func NewOptimizedTokenBlacklistRepository(
	db *gorm.DB,
	logger sharedLogging.Logger,
	cacheManager sharedCache.TokenBlacklistCacheManager,
) (*OptimizedTokenBlacklistRepository, error) {
	baseRepo := NewTokenBlacklistRepository(db, logger)

	// 创建数据库查询优化器
	queryOptimizer, err := NewDatabaseQueryOptimizer(db, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create query optimizer: %w", err)
	}

	return &OptimizedTokenBlacklistRepository{
		TokenBlacklistRepository: baseRepo,
		cacheManager:             cacheManager,
		metricsCollector:         NewTokenBlacklistMetricsCollector(),
		queryOptimizer:           queryOptimizer,
	}, nil
}

// NewOptimizedTokenBlacklistRepositoryWithConfig 使用配置创建优化的令牌黑名单仓储
func NewOptimizedTokenBlacklistRepositoryWithConfig(
	db *gorm.DB,
	logger sharedLogging.Logger,
	cacheManager sharedCache.TokenBlacklistCacheManager,
	dbConfig *QueryOptimizerConfig,
) (*OptimizedTokenBlacklistRepository, error) {
	baseRepo := NewTokenBlacklistRepository(db, logger)

	// 使用配置创建数据库查询优化器
	queryOptimizer, err := NewDatabaseQueryOptimizerWithConfig(db, logger, dbConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create query optimizer with config: %w", err)
	}

	return &OptimizedTokenBlacklistRepository{
		TokenBlacklistRepository: baseRepo,
		cacheManager:             cacheManager,
		metricsCollector:         NewTokenBlacklistMetricsCollector(),
		queryOptimizer:           queryOptimizer,
	}, nil
}

// IsBlacklisted 检查令牌是否在黑名单中（缓存优先）
// 实现缓存优先的查询路径：L1 -> L2 -> DB
func (r *OptimizedTokenBlacklistRepository) IsBlacklisted(ctx context.Context, tokenHash string) (bool, error) {
	startTime := time.Now()

	// 记录请求指标
	r.metricsCollector.RecordRequest()

	// 1. 尝试从缓存获取结果
	if r.cacheManager != nil {
		isBlacklisted, err := r.cacheManager.IsBlacklisted(ctx, tokenHash)
		if err == nil {
			// 缓存命中，记录指标并返回结果
			r.metricsCollector.RecordCacheHit()
			r.metricsCollector.RecordResponseTime(time.Since(startTime))

			r.logger.Debug("Token blacklist check - cache hit",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("is_blacklisted", isBlacklisted),
				sharedLogging.NewField("response_time_ms", time.Since(startTime).Milliseconds()),
				sharedLogging.NewField("source", "cache"),
			)

			return isBlacklisted, nil
		}

		// 缓存未命中，记录指标
		r.metricsCollector.RecordCacheMiss()

		r.logger.Debug("Token blacklist check - cache miss",
			sharedLogging.NewField("token_hash", tokenHash),
			sharedLogging.NewField("cache_error", err.Error()),
		)
	}

	// 2. 缓存未命中或不可用，查询数据库（使用优化的查询）
	var isBlacklisted bool
	var err error

	if r.queryOptimizer != nil {
		// 使用优化的预编译语句查询
		isBlacklisted, err = r.queryOptimizer.IsBlacklistedOptimized(ctx, tokenHash)
	} else {
		// 回退到原始查询方法
		isBlacklisted, err = r.TokenBlacklistRepository.IsBlacklisted(ctx, tokenHash)
	}

	if err != nil {
		r.metricsCollector.RecordDatabaseError()
		r.metricsCollector.RecordResponseTime(time.Since(startTime))
		return false, err
	}

	// 记录数据库查询指标
	r.metricsCollector.RecordDatabaseQuery()
	r.metricsCollector.RecordResponseTime(time.Since(startTime))

	// 3. 将查询结果写入缓存（异步操作，不影响响应时间）
	if r.cacheManager != nil {
		go func() {
			// 使用新的上下文避免原请求取消影响缓存更新
			cacheCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			// 计算过期时间（假设令牌有效期，这里使用默认值）
			expiresAt := time.Now().Add(24 * time.Hour) // 默认24小时过期

			if err := r.cacheManager.AddToBlacklist(cacheCtx, tokenHash, expiresAt); err != nil {
				r.logger.Warn("Failed to update cache after database query",
					sharedLogging.NewField("token_hash", tokenHash),
					sharedLogging.NewField("error", err.Error()),
				)
			}
		}()
	}

	r.logger.Debug("Token blacklist check - database query",
		sharedLogging.NewField("token_hash", tokenHash),
		sharedLogging.NewField("is_blacklisted", isBlacklisted),
		sharedLogging.NewField("response_time_ms", time.Since(startTime).Milliseconds()),
		sharedLogging.NewField("source", "database"),
	)

	return isBlacklisted, nil
}

// AddToBlacklist 添加令牌到黑名单（增强缓存同步机制）
func (r *OptimizedTokenBlacklistRepository) AddToBlacklist(ctx context.Context, tokenHash string, expiresAt time.Time, reason string) error {
	startTime := time.Now()

	// 1. 先添加到数据库
	err := r.TokenBlacklistRepository.AddToBlacklist(ctx, tokenHash, expiresAt, reason)
	if err != nil {
		r.metricsCollector.RecordDatabaseError()
		return err
	}

	// 2. 增强的缓存同步逻辑
	if r.cacheManager != nil {
		// 2.1 立即更新缓存
		if cacheErr := r.cacheManager.AddToBlacklist(ctx, tokenHash, expiresAt); cacheErr != nil {
			// 缓存更新失败，记录错误并尝试缓存失效
			r.logger.Warn("Failed to update cache after adding to blacklist, attempting cache invalidation",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("expires_at", expiresAt),
				sharedLogging.NewField("reason", reason),
				sharedLogging.NewField("cache_error", cacheErr.Error()),
			)

			// 2.2 如果更新失败，尝试使该令牌的缓存失效，确保下次查询时从数据库获取最新状态
			if invalidateErr := r.InvalidateCache(ctx, []string{tokenHash}); invalidateErr != nil {
				r.logger.Error("Failed to invalidate cache after cache update failure",
					sharedLogging.NewField("token_hash", tokenHash),
					sharedLogging.NewField("invalidate_error", invalidateErr.Error()),
				)
			}
		} else {
			// 2.3 缓存更新成功，验证缓存一致性
			if r.shouldValidateConsistency() {
				go r.validateSingleTokenConsistency(context.Background(), tokenHash, true, expiresAt)
			}
		}

		// 2.4 同步缓存层以确保L1和L2缓存的一致性
		if syncErr := r.cacheManager.SyncCacheLayers(ctx); syncErr != nil {
			r.logger.Warn("Failed to sync cache layers after adding to blacklist",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("sync_error", syncErr.Error()),
			)
		}
	}

	r.metricsCollector.RecordDatabaseQuery()
	r.metricsCollector.RecordResponseTime(time.Since(startTime))

	r.logger.Info("Token added to blacklist with enhanced cache synchronization",
		sharedLogging.NewField("token_hash", tokenHash),
		sharedLogging.NewField("expires_at", expiresAt),
		sharedLogging.NewField("reason", reason),
		sharedLogging.NewField("response_time_ms", time.Since(startTime).Milliseconds()),
	)

	return nil
}

// RemoveFromBlacklist 从黑名单中移除令牌（增强缓存同步机制）
func (r *OptimizedTokenBlacklistRepository) RemoveFromBlacklist(ctx context.Context, tokenHash string) error {
	startTime := time.Now()

	// 1. 从数据库删除
	result := r.db.WithContext(ctx).
		Where("token_hash = ?", tokenHash).
		Delete(&TokenBlacklistModel{})

	if result.Error != nil {
		r.metricsCollector.RecordDatabaseError()
		return shareddomain.NewInfrastructureError(fmt.Sprintf("failed to remove token from blacklist: %v", result.Error))
	}

	// 2. 增强的缓存同步逻辑
	if r.cacheManager != nil {
		// 2.1 立即从缓存中移除
		if cacheErr := r.cacheManager.RemoveFromBlacklist(ctx, tokenHash); cacheErr != nil {
			r.logger.Warn("Failed to remove token from cache, attempting cache invalidation",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("cache_error", cacheErr.Error()),
			)

			// 2.2 如果移除失败，尝试使该令牌的缓存失效
			if invalidateErr := r.InvalidateCache(ctx, []string{tokenHash}); invalidateErr != nil {
				r.logger.Error("Failed to invalidate cache after cache removal failure",
					sharedLogging.NewField("token_hash", tokenHash),
					sharedLogging.NewField("invalidate_error", invalidateErr.Error()),
				)
			}
		} else {
			// 2.3 缓存移除成功，验证缓存一致性
			if r.shouldValidateConsistency() {
				go r.validateSingleTokenConsistency(context.Background(), tokenHash, false, time.Time{})
			}
		}

		// 2.4 同步缓存层以确保L1和L2缓存的一致性
		if syncErr := r.cacheManager.SyncCacheLayers(ctx); syncErr != nil {
			r.logger.Warn("Failed to sync cache layers after removing from blacklist",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("sync_error", syncErr.Error()),
			)
		}
	}

	r.metricsCollector.RecordDatabaseQuery()
	r.metricsCollector.RecordResponseTime(time.Since(startTime))

	if result.RowsAffected > 0 {
		r.logger.Info("Token removed from blacklist with enhanced cache synchronization",
			sharedLogging.NewField("token_hash", tokenHash),
			sharedLogging.NewField("rows_affected", result.RowsAffected),
			sharedLogging.NewField("response_time_ms", time.Since(startTime).Milliseconds()),
		)
	} else {
		r.logger.Debug("No token found to remove from blacklist",
			sharedLogging.NewField("token_hash", tokenHash),
		)
	}

	return nil
}

// GetMetrics 获取性能指标
func (r *OptimizedTokenBlacklistRepository) GetMetrics() *TokenBlacklistMetrics {
	if r.metricsCollector == nil {
		return &TokenBlacklistMetrics{}
	}

	metrics := r.metricsCollector.GetMetrics()

	// 添加缓存统计信息
	if r.cacheManager != nil {
		cacheStats := r.cacheManager.GetStats()
		metrics.L1HitRate = cacheStats.L1Stats.HitRate
		metrics.L2HitRate = cacheStats.L2Stats.HitRate
		metrics.CacheSize = int64(cacheStats.L1Stats.Size) + cacheStats.L2Stats.Size
	}

	return metrics
}

// WarmupCache 预热缓存
func (r *OptimizedTokenBlacklistRepository) WarmupCache(ctx context.Context) error {
	if r.cacheManager == nil {
		return nil
	}

	startTime := time.Now()

	err := r.cacheManager.WarmupCache(ctx)
	if err != nil {
		r.logger.Error("Failed to warmup cache",
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("duration_ms", time.Since(startTime).Milliseconds()),
		)
		return err
	}

	r.logger.Info("Cache warmup completed",
		sharedLogging.NewField("duration_ms", time.Since(startTime).Milliseconds()),
	)

	return nil
}

// HealthCheck 健康检查
func (r *OptimizedTokenBlacklistRepository) HealthCheck(ctx context.Context) error {
	// 检查数据库连接
	if err := r.db.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		return fmt.Errorf("database health check failed: %w", err)
	}

	// 检查缓存连接
	if r.cacheManager != nil {
		// 尝试一个简单的缓存操作
		testKey := "health_check_" + fmt.Sprintf("%d", time.Now().UnixNano())
		testExpiry := time.Now().Add(time.Minute)

		if err := r.cacheManager.AddToBlacklist(ctx, testKey, testExpiry); err != nil {
			return fmt.Errorf("cache health check failed: %w", err)
		}

		// 清理测试数据
		_ = r.cacheManager.RemoveFromBlacklist(ctx, testKey)
	}

	return nil
}

// CacheSyncResult 缓存同步结果
type CacheSyncResult struct {
	Success       bool          `json:"success"`
	SyncedEntries int           `json:"synced_entries"`
	Errors        []string      `json:"errors"`
	Duration      time.Duration `json:"duration"`
}

// SyncCacheWithDatabase 同步缓存与数据库
// 确保缓存与数据库的一致性
func (r *OptimizedTokenBlacklistRepository) SyncCacheWithDatabase(ctx context.Context) (*CacheSyncResult, error) {
	if r.cacheManager == nil {
		return &CacheSyncResult{Success: true}, nil
	}

	startTime := time.Now()
	result := &CacheSyncResult{
		Success: true,
		Errors:  make([]string, 0),
	}

	// 1. 获取数据库中所有有效的黑名单条目
	var models []TokenBlacklistModel
	err := r.db.WithContext(ctx).
		Where("expires_at > ?", time.Now()).
		Find(&models).Error

	if err != nil {
		result.Success = false
		result.Errors = append(result.Errors, fmt.Sprintf("failed to fetch database entries: %v", err))
		return result, err
	}

	// 2. 批量更新缓存
	syncCount := 0
	for _, model := range models {
		if err := r.cacheManager.AddToBlacklist(ctx, model.TokenHash, model.ExpiresAt); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("failed to sync token %s: %v", model.TokenHash, err))
			result.Success = false
		} else {
			syncCount++
		}
	}

	result.SyncedEntries = syncCount
	result.Duration = time.Since(startTime)

	r.logger.Info("Cache synchronization completed",
		sharedLogging.NewField("synced_entries", syncCount),
		sharedLogging.NewField("total_entries", len(models)),
		sharedLogging.NewField("errors", len(result.Errors)),
		sharedLogging.NewField("duration_ms", result.Duration.Milliseconds()),
		sharedLogging.NewField("success", result.Success),
	)

	return result, nil
}

// InvalidateCache 使缓存失效
func (r *OptimizedTokenBlacklistRepository) InvalidateCache(ctx context.Context, tokenHashes []string) error {
	if r.cacheManager == nil {
		return nil
	}

	startTime := time.Now()
	errorCount := 0

	for _, tokenHash := range tokenHashes {
		if err := r.cacheManager.RemoveFromBlacklist(ctx, tokenHash); err != nil {
			errorCount++
			r.logger.Warn("Failed to invalidate cache entry",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("error", err.Error()),
			)
		}
	}

	r.logger.Info("Cache invalidation completed",
		sharedLogging.NewField("total_tokens", len(tokenHashes)),
		sharedLogging.NewField("errors", errorCount),
		sharedLogging.NewField("duration_ms", time.Since(startTime).Milliseconds()),
	)

	if errorCount > 0 {
		return fmt.Errorf("failed to invalidate %d out of %d cache entries", errorCount, len(tokenHashes))
	}

	return nil
}

// CleanupExpiredEntries 清理过期条目（增强版，同步缓存）
func (r *OptimizedTokenBlacklistRepository) CleanupExpiredEntries(ctx context.Context) error {
	startTime := time.Now()

	// 1. 获取即将被删除的过期条目的token hash
	var expiredHashes []string
	if r.cacheManager != nil {
		err := r.db.WithContext(ctx).
			Model(&TokenBlacklistModel{}).
			Where("expires_at <= ?", time.Now()).
			Pluck("token_hash", &expiredHashes).Error

		if err != nil {
			r.logger.Error("Failed to fetch expired token hashes for cache cleanup",
				sharedLogging.NewField("error", err.Error()),
			)
		}
	}

	// 2. 执行数据库清理
	err := r.TokenBlacklistRepository.CleanupExpiredEntries(ctx)
	if err != nil {
		return err
	}

	// 3. 同步清理缓存
	if r.cacheManager != nil && len(expiredHashes) > 0 {
		if cacheErr := r.InvalidateCache(ctx, expiredHashes); cacheErr != nil {
			r.logger.Warn("Failed to cleanup expired entries from cache",
				sharedLogging.NewField("expired_count", len(expiredHashes)),
				sharedLogging.NewField("cache_error", cacheErr.Error()),
			)
		}
	}

	r.logger.Info("Cleanup expired entries completed",
		sharedLogging.NewField("expired_count", len(expiredHashes)),
		sharedLogging.NewField("duration_ms", time.Since(startTime).Milliseconds()),
	)

	return nil
}

// CleanupExpiredEntriesBatch 批量清理过期条目（增强版，同步缓存）
func (r *OptimizedTokenBlacklistRepository) CleanupExpiredEntriesBatch(ctx context.Context, batchSize int) error {
	if batchSize <= 0 {
		batchSize = 1000
	}

	startTime := time.Now()
	totalCleaned := 0

	for {
		// 1. 获取一批过期条目的token hash
		var expiredHashes []string
		if r.cacheManager != nil {
			err := r.db.WithContext(ctx).
				Model(&TokenBlacklistModel{}).
				Where("expires_at <= ?", time.Now()).
				Limit(batchSize).
				Pluck("token_hash", &expiredHashes).Error

			if err != nil {
				return shareddomain.NewInfrastructureError(fmt.Sprintf("failed to fetch expired token hashes: %v", err))
			}

			if len(expiredHashes) == 0 {
				break // 没有更多过期条目
			}
		}

		// 2. 删除这批过期条目
		result := r.db.WithContext(ctx).
			Where("expires_at <= ?", time.Now()).
			Limit(batchSize).
			Delete(&TokenBlacklistModel{})

		if result.Error != nil {
			return shareddomain.NewInfrastructureError(fmt.Sprintf("failed to cleanup expired blacklist entries in batch: %v", result.Error))
		}

		// 3. 同步清理缓存
		if r.cacheManager != nil && len(expiredHashes) > 0 {
			if cacheErr := r.InvalidateCache(ctx, expiredHashes); cacheErr != nil {
				r.logger.Warn("Failed to cleanup batch from cache",
					sharedLogging.NewField("batch_size", len(expiredHashes)),
					sharedLogging.NewField("cache_error", cacheErr.Error()),
				)
			}
		}

		totalCleaned += int(result.RowsAffected)

		// 如果删除的行数少于批次大小，说明已经清理完毕
		if result.RowsAffected < int64(batchSize) {
			break
		}

		// 检查上下文是否被取消
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			// 继续下一批
		}
	}

	r.logger.Info("Batch cleanup completed",
		sharedLogging.NewField("total_cleaned", totalCleaned),
		sharedLogging.NewField("batch_size", batchSize),
		sharedLogging.NewField("duration_ms", time.Since(startTime).Milliseconds()),
	)

	return nil
}

// ValidateCacheConsistency 验证缓存与数据库的一致性
func (r *OptimizedTokenBlacklistRepository) ValidateCacheConsistency(ctx context.Context, sampleSize int) (*CacheConsistencyReport, error) {
	if r.cacheManager == nil {
		return &CacheConsistencyReport{
			Consistent: true,
			Message:    "Cache manager not available",
		}, nil
	}

	if sampleSize <= 0 {
		sampleSize = 100 // 默认检查100个样本
	}

	startTime := time.Now()
	report := &CacheConsistencyReport{
		Consistent:      true,
		SampleSize:      sampleSize,
		CheckedEntries:  0,
		Inconsistencies: make([]string, 0),
	}

	// 1. 随机获取一些数据库条目进行检查
	var models []TokenBlacklistModel
	err := r.db.WithContext(ctx).
		Where("expires_at > ?", time.Now()).
		Limit(sampleSize).
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to fetch sample entries: %w", err)
	}

	// 2. 检查每个条目在缓存中的状态
	for _, model := range models {
		report.CheckedEntries++

		// 检查缓存中的状态
		cached, err := r.cacheManager.IsBlacklisted(ctx, model.TokenHash)
		if err != nil {
			report.Inconsistencies = append(report.Inconsistencies,
				fmt.Sprintf("Cache error for token %s: %v", model.TokenHash, err))
			report.Consistent = false
			continue
		}

		// 数据库中存在且未过期的条目，缓存中应该也存在
		if !cached {
			report.Inconsistencies = append(report.Inconsistencies,
				fmt.Sprintf("Token %s exists in DB but not in cache", model.TokenHash))
			report.Consistent = false
		}
	}

	report.Duration = time.Since(startTime)

	r.logger.Info("Cache consistency validation completed",
		sharedLogging.NewField("sample_size", sampleSize),
		sharedLogging.NewField("checked_entries", report.CheckedEntries),
		sharedLogging.NewField("inconsistencies", len(report.Inconsistencies)),
		sharedLogging.NewField("consistent", report.Consistent),
		sharedLogging.NewField("duration_ms", report.Duration.Milliseconds()),
	)

	return report, nil
}

// CacheConsistencyReport 缓存一致性检查报告
type CacheConsistencyReport struct {
	Consistent      bool          `json:"consistent"`
	SampleSize      int           `json:"sample_size"`
	CheckedEntries  int           `json:"checked_entries"`
	Inconsistencies []string      `json:"inconsistencies"`
	Duration        time.Duration `json:"duration"`
	Message         string        `json:"message,omitempty"`
}

// GetBlacklistEntry 获取黑名单条目详情（优化版）
func (r *OptimizedTokenBlacklistRepository) GetBlacklistEntry(ctx context.Context, tokenHash string) (*domain.TokenBlacklist, error) {
	startTime := time.Now()

	if r.queryOptimizer != nil {
		// 使用优化的预编译语句查询
		model, err := r.queryOptimizer.GetBlacklistEntryOptimized(ctx, tokenHash)

		r.metricsCollector.RecordDatabaseQuery()
		r.metricsCollector.RecordResponseTime(time.Since(startTime))

		if err != nil {
			r.metricsCollector.RecordDatabaseError()
			return nil, err
		}

		// 将数据模型转换为领域对象
		return r.modelToDomain(model)
	} else {
		// 回退到原始查询方法
		return r.TokenBlacklistRepository.GetBlacklistEntry(ctx, tokenHash)
	}
}

// CountBlacklistEntries 统计黑名单条目数量（优化版）
func (r *OptimizedTokenBlacklistRepository) CountBlacklistEntries(ctx context.Context) (int64, error) {
	startTime := time.Now()

	var count int64
	var err error

	if r.queryOptimizer != nil {
		// 使用优化的预编译语句查询
		count, err = r.queryOptimizer.CountBlacklistEntriesOptimized(ctx)
	} else {
		// 回退到直接数据库查询
		err = r.db.WithContext(ctx).
			Model(&TokenBlacklistModel{}).
			Where("expires_at > ?", time.Now()).
			Count(&count).Error
	}

	r.metricsCollector.RecordDatabaseQuery()
	r.metricsCollector.RecordResponseTime(time.Since(startTime))

	if err != nil {
		r.metricsCollector.RecordDatabaseError()
		return 0, err
	}

	return count, nil
}

// GetExpiredEntriesCount 获取过期条目数量（优化版）
func (r *OptimizedTokenBlacklistRepository) GetExpiredEntriesCount(ctx context.Context) (int64, error) {
	startTime := time.Now()

	var count int64
	var err error

	if r.queryOptimizer != nil {
		// 使用优化的预编译语句查询
		count, err = r.queryOptimizer.CountExpiredEntriesOptimized(ctx)
	} else {
		// 回退到原始查询方法
		return r.TokenBlacklistRepository.GetExpiredEntriesCount(ctx)
	}

	r.metricsCollector.RecordDatabaseQuery()
	r.metricsCollector.RecordResponseTime(time.Since(startTime))

	if err != nil {
		r.metricsCollector.RecordDatabaseError()
		return 0, err
	}

	return count, nil
}

// shouldValidateConsistency 判断是否应该进行一致性验证
// 基于配置和当前系统负载决定是否执行一致性检查
func (r *OptimizedTokenBlacklistRepository) shouldValidateConsistency() bool {
	// 简单的策略：每10次操作验证一次，避免过度验证影响性能
	// 在实际生产环境中，这可以基于配置或系统负载动态调整
	return r.metricsCollector.GetTotalRequests()%10 == 0
}

// validateSingleTokenConsistency 验证单个令牌的缓存一致性
// 异步执行，不影响主流程性能
func (r *OptimizedTokenBlacklistRepository) validateSingleTokenConsistency(ctx context.Context, tokenHash string, expectedBlacklisted bool, expectedExpiresAt time.Time) {
	if r.cacheManager == nil {
		return
	}

	// 检查缓存中的状态
	cached, err := r.cacheManager.IsBlacklisted(ctx, tokenHash)
	if err != nil {
		r.logger.Warn("Failed to validate cache consistency for single token",
			sharedLogging.NewField("token_hash", tokenHash),
			sharedLogging.NewField("error", err.Error()),
		)
		return
	}

	// 检查一致性
	if cached != expectedBlacklisted {
		r.logger.Error("Cache inconsistency detected for single token",
			sharedLogging.NewField("token_hash", tokenHash),
			sharedLogging.NewField("expected_blacklisted", expectedBlacklisted),
			sharedLogging.NewField("cached_blacklisted", cached),
			sharedLogging.NewField("expires_at", expectedExpiresAt),
		)

		// 尝试修复不一致性
		if expectedBlacklisted {
			// 应该在黑名单中但缓存中没有，重新添加到缓存
			if fixErr := r.cacheManager.AddToBlacklist(ctx, tokenHash, expectedExpiresAt); fixErr != nil {
				r.logger.Error("Failed to fix cache inconsistency by adding token",
					sharedLogging.NewField("token_hash", tokenHash),
					sharedLogging.NewField("fix_error", fixErr.Error()),
				)
			}
		} else {
			// 不应该在黑名单中但缓存中有，从缓存中移除
			if fixErr := r.cacheManager.RemoveFromBlacklist(ctx, tokenHash); fixErr != nil {
				r.logger.Error("Failed to fix cache inconsistency by removing token",
					sharedLogging.NewField("token_hash", tokenHash),
					sharedLogging.NewField("fix_error", fixErr.Error()),
				)
			}
		}
	}
}

// InvalidateCacheByPattern 根据模式使缓存失效
// 实现更灵活的缓存失效策略
func (r *OptimizedTokenBlacklistRepository) InvalidateCacheByPattern(ctx context.Context, pattern string) error {
	if r.cacheManager == nil {
		return nil
	}

	startTime := time.Now()

	// 使整个缓存失效（简单策略）
	// 在实际实现中，可以根据pattern实现更精确的失效逻辑
	err := r.cacheManager.InvalidateCache(ctx)
	if err != nil {
		r.logger.Error("Failed to invalidate cache by pattern",
			sharedLogging.NewField("pattern", pattern),
			sharedLogging.NewField("error", err.Error()),
		)
		return err
	}

	r.logger.Info("Cache invalidated by pattern",
		sharedLogging.NewField("pattern", pattern),
		sharedLogging.NewField("duration_ms", time.Since(startTime).Milliseconds()),
	)

	return nil
}

// InvalidateCacheWithRetry 带重试机制的缓存失效
// 实现更可靠的缓存失效策略
func (r *OptimizedTokenBlacklistRepository) InvalidateCacheWithRetry(ctx context.Context, tokenHashes []string, maxRetries int) error {
	if r.cacheManager == nil {
		return nil
	}

	if maxRetries <= 0 {
		maxRetries = 3 // 默认重试3次
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		err := r.InvalidateCache(ctx, tokenHashes)
		if err == nil {
			if attempt > 1 {
				r.logger.Info("Cache invalidation succeeded after retry",
					sharedLogging.NewField("attempt", attempt),
					sharedLogging.NewField("token_count", len(tokenHashes)),
				)
			}
			return nil
		}

		lastErr = err
		r.logger.Warn("Cache invalidation attempt failed",
			sharedLogging.NewField("attempt", attempt),
			sharedLogging.NewField("max_retries", maxRetries),
			sharedLogging.NewField("token_count", len(tokenHashes)),
			sharedLogging.NewField("error", err.Error()),
		)

		// 在重试之间添加延迟
		if attempt < maxRetries {
			time.Sleep(time.Duration(attempt) * 100 * time.Millisecond)
		}
	}

	return fmt.Errorf("cache invalidation failed after %d attempts: %w", maxRetries, lastErr)
}

// PerformConsistencyCheck 执行全面的缓存一致性检查
// 增强版的一致性检查，支持自动修复
func (r *OptimizedTokenBlacklistRepository) PerformConsistencyCheck(ctx context.Context, options ConsistencyCheckOptions) (*EnhancedConsistencyReport, error) {
	if r.cacheManager == nil {
		return &EnhancedConsistencyReport{
			Consistent: true,
			Message:    "Cache manager not available",
		}, nil
	}

	startTime := time.Now()
	report := &EnhancedConsistencyReport{
		Consistent:      true,
		SampleSize:      options.SampleSize,
		CheckedEntries:  0,
		Inconsistencies: make([]ConsistencyIssue, 0),
		FixedIssues:     0,
		Options:         options,
	}

	if options.SampleSize <= 0 {
		options.SampleSize = 100
	}

	// 1. 检查数据库中的条目在缓存中的状态
	var models []TokenBlacklistModel
	err := r.db.WithContext(ctx).
		Where("expires_at > ?", time.Now()).
		Limit(options.SampleSize).
		Find(&models).Error

	if err != nil {
		return nil, fmt.Errorf("failed to fetch sample entries: %w", err)
	}

	// 2. 检查每个条目的一致性
	for _, model := range models {
		report.CheckedEntries++

		cached, err := r.cacheManager.IsBlacklisted(ctx, model.TokenHash)
		if err != nil {
			issue := ConsistencyIssue{
				TokenHash:   model.TokenHash,
				IssueType:   "cache_error",
				Description: fmt.Sprintf("Cache error: %v", err),
				Severity:    "high",
			}
			report.Inconsistencies = append(report.Inconsistencies, issue)
			report.Consistent = false
			continue
		}

		// 数据库中存在且未过期的条目，缓存中应该也存在
		if !cached {
			issue := ConsistencyIssue{
				TokenHash:   model.TokenHash,
				IssueType:   "missing_in_cache",
				Description: "Token exists in DB but not in cache",
				Severity:    "medium",
				ExpiresAt:   &model.ExpiresAt,
			}
			report.Inconsistencies = append(report.Inconsistencies, issue)
			report.Consistent = false

			// 如果启用自动修复，尝试修复这个问题
			if options.AutoFix {
				if fixErr := r.cacheManager.AddToBlacklist(ctx, model.TokenHash, model.ExpiresAt); fixErr != nil {
					issue.FixAttempted = true
					issue.FixError = fixErr.Error()
				} else {
					issue.FixAttempted = true
					issue.Fixed = true
					report.FixedIssues++
				}
			}
		}
	}

	report.Duration = time.Since(startTime)

	r.logger.Info("Enhanced consistency check completed",
		sharedLogging.NewField("sample_size", options.SampleSize),
		sharedLogging.NewField("checked_entries", report.CheckedEntries),
		sharedLogging.NewField("inconsistencies", len(report.Inconsistencies)),
		sharedLogging.NewField("fixed_issues", report.FixedIssues),
		sharedLogging.NewField("consistent", report.Consistent),
		sharedLogging.NewField("auto_fix", options.AutoFix),
		sharedLogging.NewField("duration_ms", report.Duration.Milliseconds()),
	)

	return report, nil
}

// ConsistencyCheckOptions 一致性检查选项
type ConsistencyCheckOptions struct {
	SampleSize int  `json:"sample_size"`
	AutoFix    bool `json:"auto_fix"`
}

// EnhancedConsistencyReport 增强的一致性检查报告
type EnhancedConsistencyReport struct {
	Consistent      bool                    `json:"consistent"`
	SampleSize      int                     `json:"sample_size"`
	CheckedEntries  int                     `json:"checked_entries"`
	Inconsistencies []ConsistencyIssue      `json:"inconsistencies"`
	FixedIssues     int                     `json:"fixed_issues"`
	Duration        time.Duration           `json:"duration"`
	Message         string                  `json:"message,omitempty"`
	Options         ConsistencyCheckOptions `json:"options"`
}

// ConsistencyIssue 一致性问题详情
type ConsistencyIssue struct {
	TokenHash    string     `json:"token_hash"`
	IssueType    string     `json:"issue_type"`
	Description  string     `json:"description"`
	Severity     string     `json:"severity"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	FixAttempted bool       `json:"fix_attempted"`
	Fixed        bool       `json:"fixed"`
	FixError     string     `json:"fix_error,omitempty"`
}

// GetDatabaseStats 获取数据库统计信息
func (r *OptimizedTokenBlacklistRepository) GetDatabaseStats() map[string]interface{} {
	if r.queryOptimizer == nil {
		return map[string]interface{}{
			"query_optimizer": "not available",
		}
	}

	stats := r.queryOptimizer.GetConnectionPoolStats()
	stats["query_timeout"] = r.queryOptimizer.GetQueryTimeout().String()
	stats["max_retries"] = r.queryOptimizer.GetMaxRetries()

	return stats
}

// SetQueryTimeout 设置查询超时时间
func (r *OptimizedTokenBlacklistRepository) SetQueryTimeout(timeout time.Duration) {
	if r.queryOptimizer != nil {
		r.queryOptimizer.SetQueryTimeout(timeout)
	}
}

// SetMaxRetries 设置最大重试次数
func (r *OptimizedTokenBlacklistRepository) SetMaxRetries(maxRetries int) {
	if r.queryOptimizer != nil {
		r.queryOptimizer.SetMaxRetries(maxRetries)
	}
}

// Close 关闭优化的仓储（清理资源）
func (r *OptimizedTokenBlacklistRepository) Close() error {
	if r.queryOptimizer != nil {
		return r.queryOptimizer.Close()
	}
	return nil
}
