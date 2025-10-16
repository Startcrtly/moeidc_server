package cache

import (
	"context"
	"fmt"
	"sync"
	"time"

	sharedLogging "moeserver/shared/infrastructure/logging"
)

// TokenBlacklistCacheManagerImpl 令牌黑名单缓存管理器实现
type TokenBlacklistCacheManagerImpl struct {
	config     TokenBlacklistCacheConfig
	l1Cache    *TokenBlacklistL1Cache
	l2Cache    *TokenBlacklistL2Cache
	logger     sharedLogging.Logger
	stats      TokenBlacklistCacheStats
	statsMutex sync.RWMutex

	// 性能监控
	responseTimeTracker *ResponseTimeTracker
}

// ResponseTimeTracker 响应时间跟踪器
type ResponseTimeTracker struct {
	samples    []time.Duration
	mutex      sync.RWMutex
	maxSamples int
}

// NewResponseTimeTracker 创建响应时间跟踪器
func NewResponseTimeTracker(maxSamples int) *ResponseTimeTracker {
	return &ResponseTimeTracker{
		samples:    make([]time.Duration, 0, maxSamples),
		maxSamples: maxSamples,
	}
}

// AddSample 添加响应时间样本
func (r *ResponseTimeTracker) AddSample(duration time.Duration) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	if len(r.samples) >= r.maxSamples {
		// 移除最旧的样本
		r.samples = r.samples[1:]
	}
	r.samples = append(r.samples, duration)
}

// GetStats 获取响应时间统计
func (r *ResponseTimeTracker) GetStats() (avg, p95, p99 time.Duration) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	if len(r.samples) == 0 {
		return 0, 0, 0
	}

	// 计算平均值
	var total time.Duration
	for _, sample := range r.samples {
		total += sample
	}
	avg = total / time.Duration(len(r.samples))

	// 计算百分位数（简化实现）
	if len(r.samples) >= 20 {
		p95Index := int(float64(len(r.samples)) * 0.95)
		p99Index := int(float64(len(r.samples)) * 0.99)

		// 简单排序获取百分位数
		sorted := make([]time.Duration, len(r.samples))
		copy(sorted, r.samples)

		// 简单的冒泡排序（对于小数据集足够）
		for i := 0; i < len(sorted); i++ {
			for j := 0; j < len(sorted)-1-i; j++ {
				if sorted[j] > sorted[j+1] {
					sorted[j], sorted[j+1] = sorted[j+1], sorted[j]
				}
			}
		}

		if p95Index < len(sorted) {
			p95 = sorted[p95Index]
		}
		if p99Index < len(sorted) {
			p99 = sorted[p99Index]
		}
	}

	return avg, p95, p99
}

// NewTokenBlacklistCacheManagerImpl 创建令牌黑名单缓存管理器实现
func NewTokenBlacklistCacheManagerImpl(
	config TokenBlacklistCacheConfig,
	dragonflyClient *DragonflyClient,
	logger sharedLogging.Logger,
) *TokenBlacklistCacheManagerImpl {

	manager := &TokenBlacklistCacheManagerImpl{
		config:              config,
		logger:              logger,
		responseTimeTracker: NewResponseTimeTracker(1000),
	}

	// 初始化L1缓存
	if config.L1Config.Enabled {
		manager.l1Cache = NewTokenBlacklistL1Cache(config.L1Config)
	}

	// 初始化L2缓存
	if config.L2Config.Enabled && dragonflyClient != nil {
		manager.l2Cache = NewTokenBlacklistL2Cache(config.L2Config, dragonflyClient)
	}

	return manager
}

// IsBlacklisted 检查令牌是否在黑名单中（增强的瀑布式查找）
func (m *TokenBlacklistCacheManagerImpl) IsBlacklisted(ctx context.Context, tokenHash string) (bool, error) {
	startTime := time.Now()
	defer func() {
		m.responseTimeTracker.AddSample(time.Since(startTime))
	}()

	m.incrementTotalRequests()

	// 1. 检查L1缓存（最快）
	if m.l1Cache != nil && m.config.L1Config.Enabled {
		if entry, found := m.l1Cache.Get(ctx, tokenHash); found {
			m.incrementTotalHits()
			m.logger.Debug("Cache hit in L1",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("is_blacklisted", entry.IsBlacklisted),
			)
			return entry.IsBlacklisted, nil
		}
	}

	// 2. 检查L2缓存（中等速度）
	if m.l2Cache != nil && m.config.L2Config.Enabled {
		if entry, found := m.l2Cache.Get(ctx, tokenHash); found {
			// 异步将结果写入L1缓存以提升后续访问性能
			if m.l1Cache != nil && m.config.L1Config.Enabled {
				go func() {
					l1Entry := NewL1CacheEntry(entry.IsBlacklisted, entry.ExpiresAt)
					if err := m.l1Cache.Set(context.Background(), tokenHash, l1Entry); err != nil {
						m.logger.Warn("Failed to populate L1 cache from L2",
							sharedLogging.NewField("token_hash", tokenHash),
							sharedLogging.NewField("error", err.Error()),
						)
					}
				}()
			}

			m.incrementTotalHits()
			m.logger.Debug("Cache hit in L2",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("is_blacklisted", entry.IsBlacklisted),
			)
			return entry.IsBlacklisted, nil
		}
	}

	// 3. 缓存完全未命中，需要查询数据库（由调用方处理）
	m.incrementTotalMisses()
	m.logger.Debug("Cache miss for token",
		sharedLogging.NewField("token_hash", tokenHash),
	)
	return false, ErrCacheKeyNotFound
}

// AddToBlacklist 添加令牌到黑名单缓存（增强的一致性策略）
func (m *TokenBlacklistCacheManagerImpl) AddToBlacklist(ctx context.Context, tokenHash string, expiresAt time.Time) error {
	startTime := time.Now()
	defer func() {
		m.responseTimeTracker.AddSample(time.Since(startTime))
	}()

	// 使用写入优先策略：先写L2（持久性更强），再写L1（速度更快）
	var errors []error
	var l2Success, l1Success bool

	// 1. 优先更新L2缓存（分布式缓存，持久性更强）
	if m.l2Cache != nil && m.config.L2Config.Enabled {
		l2Entry := NewL2CacheEntry(tokenHash, true, expiresAt, "blacklisted")
		if err := m.l2Cache.Set(ctx, tokenHash, l2Entry); err != nil {
			errors = append(errors, fmt.Errorf("L2 cache update failed: %w", err))
			m.logger.Error("L2 cache update failed",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("error", err.Error()),
			)
		} else {
			l2Success = true
			m.logger.Debug("L2 cache updated successfully",
				sharedLogging.NewField("token_hash", tokenHash),
			)
		}
	}

	// 2. 更新L1缓存（本地缓存，速度更快）
	if m.l1Cache != nil && m.config.L1Config.Enabled {
		l1Entry := NewL1CacheEntry(true, expiresAt)
		if err := m.l1Cache.Set(ctx, tokenHash, l1Entry); err != nil {
			errors = append(errors, fmt.Errorf("L1 cache update failed: %w", err))
			m.logger.Error("L1 cache update failed",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("error", err.Error()),
			)
		} else {
			l1Success = true
			m.logger.Debug("L1 cache updated successfully",
				sharedLogging.NewField("token_hash", tokenHash),
			)
		}
	}

	// 3. 记录缓存更新状态
	m.logger.Info("Cache update completed",
		sharedLogging.NewField("token_hash", tokenHash),
		sharedLogging.NewField("l1_success", l1Success),
		sharedLogging.NewField("l2_success", l2Success),
		sharedLogging.NewField("expires_at", expiresAt),
	)

	// 4. 如果有错误但至少一个缓存成功，仍然返回成功（降级处理）
	if len(errors) > 0 {
		if !l1Success && !l2Success {
			// 所有缓存都失败，返回错误
			return fmt.Errorf("all cache updates failed: %v", errors)
		}
		// 部分成功，记录警告但不返回错误
		m.logger.Warn("Partial cache update success",
			sharedLogging.NewField("token_hash", tokenHash),
			sharedLogging.NewField("errors", fmt.Sprintf("%v", errors)),
		)
	}

	return nil
}

// RemoveFromBlacklist 从缓存中移除令牌（增强的一致性删除）
func (m *TokenBlacklistCacheManagerImpl) RemoveFromBlacklist(ctx context.Context, tokenHash string) error {
	startTime := time.Now()
	defer func() {
		m.responseTimeTracker.AddSample(time.Since(startTime))
	}()

	// 使用并行删除策略提高效率
	var errors []error
	var l1Success, l2Success bool = true, true // 默认为true，如果缓存未启用则视为成功

	// 创建错误通道用于并行操作
	errChan := make(chan error, 2)
	var wg sync.WaitGroup

	// 1. 并行从L1缓存删除
	if m.l1Cache != nil && m.config.L1Config.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := m.l1Cache.Delete(ctx, tokenHash); err != nil {
				l1Success = false
				errChan <- fmt.Errorf("L1 cache deletion failed: %w", err)
				m.logger.Error("L1 cache deletion failed",
					sharedLogging.NewField("token_hash", tokenHash),
					sharedLogging.NewField("error", err.Error()),
				)
			} else {
				m.logger.Debug("L1 cache deletion successful",
					sharedLogging.NewField("token_hash", tokenHash),
				)
			}
		}()
	}

	// 2. 并行从L2缓存删除
	if m.l2Cache != nil && m.config.L2Config.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := m.l2Cache.Delete(ctx, tokenHash); err != nil {
				l2Success = false
				errChan <- fmt.Errorf("L2 cache deletion failed: %w", err)
				m.logger.Error("L2 cache deletion failed",
					sharedLogging.NewField("token_hash", tokenHash),
					sharedLogging.NewField("error", err.Error()),
				)
			} else {
				m.logger.Debug("L2 cache deletion successful",
					sharedLogging.NewField("token_hash", tokenHash),
				)
			}
		}()
	}

	// 3. 等待所有删除操作完成
	wg.Wait()
	close(errChan)

	// 4. 收集错误
	for err := range errChan {
		errors = append(errors, err)
	}

	// 5. 记录删除状态
	m.logger.Info("Cache deletion completed",
		sharedLogging.NewField("token_hash", tokenHash),
		sharedLogging.NewField("l1_success", l1Success),
		sharedLogging.NewField("l2_success", l2Success),
	)

	// 6. 错误处理策略：只要有一个缓存删除成功就认为操作成功
	if len(errors) > 0 {
		if !l1Success && !l2Success {
			// 所有删除都失败
			return fmt.Errorf("all cache deletions failed: %v", errors)
		}
		// 部分成功，记录警告但不返回错误
		m.logger.Warn("Partial cache deletion success",
			sharedLogging.NewField("token_hash", tokenHash),
			sharedLogging.NewField("errors", fmt.Sprintf("%v", errors)),
		)
	}

	return nil
}

// WarmupCache 预热缓存（增强的预热机制）
func (m *TokenBlacklistCacheManagerImpl) WarmupCache(ctx context.Context) error {
	if !m.config.WarmupConfig.Enabled {
		m.logger.Info("Cache warmup is disabled")
		return nil
	}

	startTime := time.Now()
	m.logger.Info("Starting enhanced cache warmup",
		sharedLogging.NewField("batch_size", m.config.WarmupConfig.BatchSize),
		sharedLogging.NewField("max_records", m.config.WarmupConfig.MaxRecords),
	)

	// 检查缓存可用性
	if err := m.checkCacheAvailability(ctx); err != nil {
		m.logger.Warn("Cache availability check failed during warmup",
			sharedLogging.NewField("error", err.Error()),
		)
		// 不阻塞预热过程，继续执行
	}

	// 预热逻辑需要与数据库仓储配合，这里提供接口
	// 实际实现会在仓储层调用此方法时提供数据

	m.logger.Info("Cache warmup interface ready",
		sharedLogging.NewField("duration", time.Since(startTime)),
	)

	return nil
}

// checkCacheAvailability 检查缓存可用性
func (m *TokenBlacklistCacheManagerImpl) checkCacheAvailability(ctx context.Context) error {
	var errors []error

	// 检查L1缓存
	if m.l1Cache != nil && m.config.L1Config.Enabled {
		if err := m.l1Cache.HealthCheck(ctx); err != nil {
			errors = append(errors, fmt.Errorf("L1 cache unavailable: %w", err))
		}
	}

	// 检查L2缓存
	if m.l2Cache != nil && m.config.L2Config.Enabled {
		if err := m.l2Cache.HealthCheck(ctx); err != nil {
			errors = append(errors, fmt.Errorf("L2 cache unavailable: %w", err))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("cache availability issues: %v", errors)
	}

	return nil
}

// WarmupCacheWithData 使用提供的数据预热缓存（增强的批量预热）
func (m *TokenBlacklistCacheManagerImpl) WarmupCacheWithData(ctx context.Context, entries []WarmupEntry) error {
	if !m.config.WarmupConfig.Enabled || len(entries) == 0 {
		m.logger.Info("Cache warmup skipped",
			sharedLogging.NewField("enabled", m.config.WarmupConfig.Enabled),
			sharedLogging.NewField("entries_count", len(entries)),
		)
		return nil
	}

	startTime := time.Now()
	batchSize := m.config.WarmupConfig.BatchSize
	if batchSize <= 0 {
		batchSize = 100
	}

	// 限制最大记录数
	maxRecords := m.config.WarmupConfig.MaxRecords
	if maxRecords > 0 && len(entries) > maxRecords {
		entries = entries[:maxRecords]
		m.logger.Info("Limiting warmup entries to max records",
			sharedLogging.NewField("max_records", maxRecords),
		)
	}

	m.logger.Info("Starting batch warmup process",
		sharedLogging.NewField("total_entries", len(entries)),
		sharedLogging.NewField("batch_size", batchSize),
	)

	var successCount, failureCount int
	totalBatches := (len(entries) + batchSize - 1) / batchSize

	// 分批处理，使用并发控制
	for i := 0; i < len(entries); i += batchSize {
		end := i + batchSize
		if end > len(entries) {
			end = len(entries)
		}

		batch := entries[i:end]
		batchNum := (i / batchSize) + 1

		m.logger.Debug("Processing warmup batch",
			sharedLogging.NewField("batch_number", batchNum),
			sharedLogging.NewField("total_batches", totalBatches),
			sharedLogging.NewField("batch_size", len(batch)),
		)

		if err := m.warmupBatchEnhanced(ctx, batch, batchNum); err != nil {
			failureCount += len(batch)
			m.logger.Warn("Batch warmup failed",
				sharedLogging.NewField("batch_number", batchNum),
				sharedLogging.NewField("batch_start", i),
				sharedLogging.NewField("batch_size", len(batch)),
				sharedLogging.NewField("error", err.Error()),
			)
		} else {
			successCount += len(batch)
		}

		// 检查上下文是否被取消
		select {
		case <-ctx.Done():
			m.logger.Warn("Cache warmup cancelled",
				sharedLogging.NewField("processed_entries", successCount),
				sharedLogging.NewField("cancelled_at_batch", batchNum),
			)
			return ctx.Err()
		default:
		}

		// 添加小延迟避免过度占用资源
		if batchNum < totalBatches {
			time.Sleep(10 * time.Millisecond)
		}
	}

	duration := time.Since(startTime)
	m.logger.Info("Cache warmup completed",
		sharedLogging.NewField("total_entries", len(entries)),
		sharedLogging.NewField("success_count", successCount),
		sharedLogging.NewField("failure_count", failureCount),
		sharedLogging.NewField("duration", duration),
		sharedLogging.NewField("entries_per_second", float64(successCount)/duration.Seconds()),
	)

	return nil
}

// warmupBatchEnhanced 增强的预热批次处理
func (m *TokenBlacklistCacheManagerImpl) warmupBatchEnhanced(ctx context.Context, entries []WarmupEntry, batchNum int) error {
	var errors []error
	var l1Success, l2Success bool = true, true

	// 过滤过期条目
	validEntries := make([]WarmupEntry, 0, len(entries))
	now := time.Now()
	for _, entry := range entries {
		if entry.ExpiresAt.After(now) {
			validEntries = append(validEntries, entry)
		}
	}

	if len(validEntries) == 0 {
		m.logger.Debug("No valid entries in batch",
			sharedLogging.NewField("batch_number", batchNum),
			sharedLogging.NewField("original_count", len(entries)),
		)
		return nil
	}

	// 使用并行处理提高效率
	var wg sync.WaitGroup
	errChan := make(chan error, 2)

	// 1. 并行预热L2缓存（批量操作）
	if m.l2Cache != nil && m.config.L2Config.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l2Entries := make(map[string]*L2CacheEntry)
			for _, entry := range validEntries {
				l2Entries[entry.TokenHash] = NewL2CacheEntry(
					entry.TokenHash,
					entry.IsBlacklisted,
					entry.ExpiresAt,
					entry.Reason,
				)
			}

			if err := m.l2Cache.SetBatch(ctx, l2Entries); err != nil {
				l2Success = false
				errChan <- fmt.Errorf("L2 cache batch warmup failed: %w", err)
			}
		}()
	}

	// 2. 并行预热L1缓存（逐个添加，避免内存压力）
	if m.l1Cache != nil && m.config.L1Config.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var l1Errors []error
			for _, entry := range validEntries {
				l1Entry := NewL1CacheEntry(entry.IsBlacklisted, entry.ExpiresAt)
				if err := m.l1Cache.Set(ctx, entry.TokenHash, l1Entry); err != nil {
					l1Errors = append(l1Errors, err)
				}
			}

			if len(l1Errors) > 0 {
				l1Success = false
				errChan <- fmt.Errorf("L1 cache warmup errors: %d/%d failed", len(l1Errors), len(validEntries))
			}
		}()
	}

	// 3. 等待所有预热操作完成
	wg.Wait()
	close(errChan)

	// 4. 收集错误
	for err := range errChan {
		errors = append(errors, err)
	}

	// 5. 记录批次预热结果
	m.logger.Debug("Batch warmup completed",
		sharedLogging.NewField("batch_number", batchNum),
		sharedLogging.NewField("valid_entries", len(validEntries)),
		sharedLogging.NewField("l1_success", l1Success),
		sharedLogging.NewField("l2_success", l2Success),
	)

	// 6. 错误处理：只要有一个缓存预热成功就认为批次成功
	if len(errors) > 0 {
		if !l1Success && !l2Success {
			return fmt.Errorf("batch %d: all cache warmup failed: %v", batchNum, errors)
		}
		// 部分成功，记录警告但不返回错误
		m.logger.Warn("Partial batch warmup success",
			sharedLogging.NewField("batch_number", batchNum),
			sharedLogging.NewField("errors", fmt.Sprintf("%v", errors)),
		)
	}

	return nil
}

// GetStats 获取缓存统计信息
func (m *TokenBlacklistCacheManagerImpl) GetStats() TokenBlacklistCacheStats {
	m.statsMutex.RLock()
	defer m.statsMutex.RUnlock()

	stats := m.stats

	// 获取L1缓存统计
	if m.l1Cache != nil {
		stats.L1Stats = m.l1Cache.GetStats()
	}

	// 获取L2缓存统计
	if m.l2Cache != nil {
		stats.L2Stats = m.l2Cache.GetStats(context.Background())
	}

	// 计算整体命中率
	if stats.TotalRequests > 0 {
		stats.OverallHitRate = float64(stats.TotalHits) / float64(stats.TotalRequests)
	}

	// 获取响应时间统计
	stats.AvgResponseTime, stats.P95ResponseTime, stats.P99ResponseTime = m.responseTimeTracker.GetStats()

	// 计算黑名单大小
	stats.BlacklistSize = int64(stats.L1Stats.Size) + stats.L2Stats.Size
	stats.LastUpdated = time.Now()

	return stats
}

// InvalidateCache 使缓存失效
func (m *TokenBlacklistCacheManagerImpl) InvalidateCache(ctx context.Context) error {
	var errors []error

	// 清空L1缓存
	if m.l1Cache != nil {
		if err := m.l1Cache.Clear(ctx); err != nil {
			errors = append(errors, fmt.Errorf("L1 cache invalidation failed: %w", err))
		}
	}

	// 清空L2缓存
	if m.l2Cache != nil {
		if err := m.l2Cache.Clear(ctx); err != nil {
			errors = append(errors, fmt.Errorf("L2 cache invalidation failed: %w", err))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("cache invalidation errors: %v", errors)
	}

	return nil
}

// HealthCheck 健康检查
func (m *TokenBlacklistCacheManagerImpl) HealthCheck(ctx context.Context) error {
	var errors []error

	// 检查L1缓存
	if m.l1Cache != nil {
		if err := m.l1Cache.HealthCheck(ctx); err != nil {
			errors = append(errors, fmt.Errorf("L1 cache health check failed: %w", err))
		}
	}

	// 检查L2缓存
	if m.l2Cache != nil {
		if err := m.l2Cache.HealthCheck(ctx); err != nil {
			errors = append(errors, fmt.Errorf("L2 cache health check failed: %w", err))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("cache health check errors: %v", errors)
	}

	return nil
}

// Close 关闭缓存管理器
func (m *TokenBlacklistCacheManagerImpl) Close() error {
	var errors []error

	// 关闭L1缓存
	if m.l1Cache != nil {
		if err := m.l1Cache.Close(); err != nil {
			errors = append(errors, fmt.Errorf("L1 cache close failed: %w", err))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("cache close errors: %v", errors)
	}

	return nil
}

// incrementTotalRequests 增加总请求数
func (m *TokenBlacklistCacheManagerImpl) incrementTotalRequests() {
	m.statsMutex.Lock()
	defer m.statsMutex.Unlock()
	m.stats.TotalRequests++
}

// incrementTotalHits 增加总命中数
func (m *TokenBlacklistCacheManagerImpl) incrementTotalHits() {
	m.statsMutex.Lock()
	defer m.statsMutex.Unlock()
	m.stats.TotalHits++
}

// incrementTotalMisses 增加总未命中数
func (m *TokenBlacklistCacheManagerImpl) incrementTotalMisses() {
	m.statsMutex.Lock()
	defer m.statsMutex.Unlock()
	m.stats.TotalMisses++
}

// PopulateCacheFromDB 从数据库查询结果填充缓存（用于缓存未命中后的回填）
func (m *TokenBlacklistCacheManagerImpl) PopulateCacheFromDB(ctx context.Context, tokenHash string, isBlacklisted bool, expiresAt time.Time) error {
	// 使用异步方式填充缓存，避免阻塞主流程
	go func() {
		// 创建带超时的上下文，避免长时间阻塞
		fillCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var errors []error

		// 填充L2缓存（优先级更高，因为是分布式的）
		if m.l2Cache != nil && m.config.L2Config.Enabled {
			l2Entry := NewL2CacheEntry(tokenHash, isBlacklisted, expiresAt, "db_backfill")
			if err := m.l2Cache.Set(fillCtx, tokenHash, l2Entry); err != nil {
				errors = append(errors, fmt.Errorf("L2 cache backfill failed: %w", err))
			}
		}

		// 填充L1缓存
		if m.l1Cache != nil && m.config.L1Config.Enabled {
			l1Entry := NewL1CacheEntry(isBlacklisted, expiresAt)
			if err := m.l1Cache.Set(fillCtx, tokenHash, l1Entry); err != nil {
				errors = append(errors, fmt.Errorf("L1 cache backfill failed: %w", err))
			}
		}

		// 记录回填结果
		if len(errors) > 0 {
			m.logger.Warn("Cache backfill partially failed",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("errors", fmt.Sprintf("%v", errors)),
			)
		} else {
			m.logger.Debug("Cache backfill successful",
				sharedLogging.NewField("token_hash", tokenHash),
				sharedLogging.NewField("is_blacklisted", isBlacklisted),
			)
		}
	}()

	return nil
}

// BatchPopulateCacheFromDB 批量从数据库查询结果填充缓存
func (m *TokenBlacklistCacheManagerImpl) BatchPopulateCacheFromDB(ctx context.Context, entries []WarmupEntry) error {
	if len(entries) == 0 {
		return nil
	}

	// 使用异步方式批量填充缓存
	go func() {
		fillCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		// 分批处理，避免一次性处理过多数据
		batchSize := 50
		for i := 0; i < len(entries); i += batchSize {
			end := i + batchSize
			if end > len(entries) {
				end = len(entries)
			}

			batch := entries[i:end]
			if err := m.warmupBatchEnhanced(fillCtx, batch, i/batchSize+1); err != nil {
				m.logger.Warn("Batch cache backfill failed",
					sharedLogging.NewField("batch_start", i),
					sharedLogging.NewField("batch_size", len(batch)),
					sharedLogging.NewField("error", err.Error()),
				)
			}

			// 检查上下文是否被取消
			select {
			case <-fillCtx.Done():
				m.logger.Warn("Batch cache backfill cancelled")
				return
			default:
			}
		}

		m.logger.Info("Batch cache backfill completed",
			sharedLogging.NewField("total_entries", len(entries)),
		)
	}()

	return nil
}

// SyncCacheLayers 同步缓存层（确保L1和L2缓存一致性）
func (m *TokenBlacklistCacheManagerImpl) SyncCacheLayers(ctx context.Context) error {
	if m.l1Cache == nil || m.l2Cache == nil {
		return nil
	}

	m.logger.Info("Starting cache layer synchronization")
	startTime := time.Now()

	// 获取L2缓存中的所有键
	l2Keys, err := m.l2Cache.GetKeys(ctx)
	if err != nil {
		return fmt.Errorf("failed to get L2 cache keys: %w", err)
	}

	// 获取L1缓存中的所有键
	l1Keys := m.l1Cache.GetKeys()

	// 创建键的映射以便快速查找
	l1KeyMap := make(map[string]bool)
	for _, key := range l1Keys {
		l1KeyMap[key] = true
	}

	var syncCount int
	batchSize := 100

	// 分批同步L2到L1
	for i := 0; i < len(l2Keys); i += batchSize {
		end := i + batchSize
		if end > len(l2Keys) {
			end = len(l2Keys)
		}

		batch := l2Keys[i:end]

		// 批量获取L2缓存条目
		l2Entries, err := m.l2Cache.GetBatch(ctx, batch)
		if err != nil {
			m.logger.Warn("Failed to get L2 batch during sync",
				sharedLogging.NewField("batch_start", i),
				sharedLogging.NewField("error", err.Error()),
			)
			continue
		}

		// 同步到L1缓存
		for tokenHash, l2Entry := range l2Entries {
			if !l1KeyMap[tokenHash] {
				// L1中不存在，从L2同步
				l1Entry := NewL1CacheEntry(l2Entry.IsBlacklisted, l2Entry.ExpiresAt)
				if err := m.l1Cache.Set(ctx, tokenHash, l1Entry); err != nil {
					m.logger.Warn("Failed to sync entry to L1",
						sharedLogging.NewField("token_hash", tokenHash),
						sharedLogging.NewField("error", err.Error()),
					)
				} else {
					syncCount++
				}
			}
		}

		// 检查上下文是否被取消
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
	}

	duration := time.Since(startTime)
	m.logger.Info("Cache layer synchronization completed",
		sharedLogging.NewField("synced_entries", syncCount),
		sharedLogging.NewField("l1_keys", len(l1Keys)),
		sharedLogging.NewField("l2_keys", len(l2Keys)),
		sharedLogging.NewField("duration", duration),
	)

	return nil
}

// GetCacheCoordinationStats 获取缓存协调统计信息
func (m *TokenBlacklistCacheManagerImpl) GetCacheCoordinationStats() CacheCoordinationStats {
	stats := m.GetStats()

	return CacheCoordinationStats{
		L1Stats:          stats.L1Stats,
		L2Stats:          stats.L2Stats,
		OverallHitRate:   stats.OverallHitRate,
		AvgResponseTime:  stats.AvgResponseTime,
		P95ResponseTime:  stats.P95ResponseTime,
		P99ResponseTime:  stats.P99ResponseTime,
		TotalRequests:    stats.TotalRequests,
		TotalHits:        stats.TotalHits,
		TotalMisses:      stats.TotalMisses,
		CacheConsistency: m.calculateCacheConsistency(),
		LastSyncTime:     time.Now(), // 实际应用中应该记录真实的同步时间
	}
}

// calculateCacheConsistency 计算缓存一致性指标
func (m *TokenBlacklistCacheManagerImpl) calculateCacheConsistency() float64 {
	// 简化的一致性计算：基于L1和L2的命中率差异
	l1Stats := m.l1Cache.GetStats()
	l2Stats := m.l2Cache.GetStats(context.Background())

	if l1Stats.HitRate == 0 && l2Stats.HitRate == 0 {
		return 1.0 // 都为空时认为是一致的
	}

	// 计算命中率差异，差异越小一致性越高
	diff := l1Stats.HitRate - l2Stats.HitRate
	if diff < 0 {
		diff = -diff
	}

	consistency := 1.0 - diff
	if consistency < 0 {
		consistency = 0
	}

	return consistency
}
