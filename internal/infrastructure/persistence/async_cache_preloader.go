package persistence

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"moeserver/internal/domain"
)

// AsyncCachePreloader 异步缓存预加载器
type AsyncCachePreloader struct {
	cache      RBACCache
	repository domain.RBACRepository
	config     *PreloaderConfig
	
	// 工作队列
	preloadQueue chan PreloadTask
	
	// 控制
	stopChan chan struct{}
	wg       sync.WaitGroup
	
	// 统计
	mu                sync.RWMutex
	preloadCount      int64
	successCount      int64
	failureCount      int64
	avgPreloadTime    time.Duration
}

// PreloaderConfig 预加载器配置
type PreloaderConfig struct {
	// 工作协程数
	WorkerCount int
	
	// 队列大小
	QueueSize int
	
	// 预加载超时
	PreloadTimeout time.Duration
	
	// 批量大小
	BatchSize int
	
	// 预加载策略
	Strategy PreloadStrategy
	
	// 启用预加载
	EnablePreload bool
	
	// 预热间隔
	WarmupInterval time.Duration
}

// PreloadStrategy 预加载策略
type PreloadStrategy struct {
	// 预加载用户权限
	PreloadUserPermissions bool
	
	// 预加载角色权限
	PreloadRolePermissions bool
	
	// 预加载用户角色
	PreloadUserRoles bool
	
	// 预加载常用权限检查
	PreloadCommonPermissionChecks bool
	
	// 智能预测
	EnableSmartPrediction bool
}

// PreloadTask 预加载任务
type PreloadTask struct {
	Type     PreloadTaskType
	UserID   string
	RoleID   string
	Priority int
	Context  context.Context
}

// PreloadTaskType 预加载任务类型
type PreloadTaskType int

const (
	PreloadUserPermissions PreloadTaskType = iota
	PreloadRolePermissions
	PreloadUserRoles
	PreloadPermissionChecks
	PreloadBatch
)

// NewAsyncCachePreloader 创建异步缓存预加载器
func NewAsyncCachePreloader(
	cache RBACCache,
	repository domain.RBACRepository,
	config *PreloaderConfig,
) *AsyncCachePreloader {
	if config == nil {
		config = &PreloaderConfig{
			WorkerCount:    5,
			QueueSize:      1000,
			PreloadTimeout: 30 * time.Second,
			BatchSize:      50,
			Strategy: PreloadStrategy{
				PreloadUserPermissions:        true,
				PreloadRolePermissions:        true,
				PreloadUserRoles:              true,
				PreloadCommonPermissionChecks: true,
				EnableSmartPrediction:         true,
			},
			EnablePreload:  true,
			WarmupInterval: 10 * time.Minute,
		}
	}

	return &AsyncCachePreloader{
		cache:        cache,
		repository:   repository,
		config:       config,
		preloadQueue: make(chan PreloadTask, config.QueueSize),
		stopChan:     make(chan struct{}),
	}
}

// Start 启动预加载器
func (p *AsyncCachePreloader) Start(ctx context.Context) error {
	if !p.config.EnablePreload {
		return nil
	}

	// 启动工作协程
	for i := 0; i < p.config.WorkerCount; i++ {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}

	// 启动定期预热
	p.wg.Add(1)
	go p.periodicWarmup(ctx)

	log.Printf("Async cache preloader started with %d workers", p.config.WorkerCount)
	return nil
}

// Stop 停止预加载器
func (p *AsyncCachePreloader) Stop() error {
	close(p.stopChan)
	p.wg.Wait()
	log.Printf("Async cache preloader stopped")
	return nil
}

// worker 工作协程
func (p *AsyncCachePreloader) worker(ctx context.Context, workerID int) {
	defer p.wg.Done()
	
	log.Printf("Preloader worker %d started", workerID)

	for {
		select {
		case <-ctx.Done():
			return
		case <-p.stopChan:
			return
		case task := <-p.preloadQueue:
			start := time.Now()
			
			if err := p.processTask(task); err != nil {
				p.mu.Lock()
				p.failureCount++
				p.mu.Unlock()
				log.Printf("Worker %d failed to process task: %v", workerID, err)
			} else {
				p.mu.Lock()
				p.successCount++
				p.preloadCount++
				
				// 更新平均预加载时间
				duration := time.Since(start)
				if p.avgPreloadTime == 0 {
					p.avgPreloadTime = duration
				} else {
					p.avgPreloadTime = (p.avgPreloadTime + duration) / 2
				}
				p.mu.Unlock()
			}
		}
	}
}

// processTask 处理预加载任务
func (p *AsyncCachePreloader) processTask(task PreloadTask) error {
	taskCtx, cancel := context.WithTimeout(task.Context, p.config.PreloadTimeout)
	defer cancel()

	switch task.Type {
	case PreloadUserPermissions:
		return p.preloadUserPermissions(taskCtx, task.UserID)
	case PreloadRolePermissions:
		return p.preloadRolePermissions(taskCtx, task.RoleID)
	case PreloadUserRoles:
		return p.preloadUserRoles(taskCtx, task.UserID)
	case PreloadPermissionChecks:
		return p.preloadPermissionChecks(taskCtx, task.UserID)
	case PreloadBatch:
		return p.preloadBatch(taskCtx)
	default:
		return fmt.Errorf("unknown task type: %d", task.Type)
	}
}

// preloadUserPermissions 预加载用户权限
func (p *AsyncCachePreloader) preloadUserPermissions(ctx context.Context, userID string) error {
	if !p.config.Strategy.PreloadUserPermissions {
		return nil
	}

	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户角色
	userRoles, err := p.repository.FindActiveUserRoles(ctx, userIDObj)
	if err != nil {
		return fmt.Errorf("failed to find user roles: %w", err)
	}

	// 收集所有权限
	permissionSet := make(map[string]bool)
	for _, userRole := range userRoles {
		permissions, err := p.repository.FindRolePermissions(ctx, userRole.RoleID())
		if err != nil {
			continue // 跳过查询失败的角色
		}

		for _, permission := range permissions {
			permissionSet[permission.Code().Value()] = true
		}
	}

	// 转换为切片
	permissions := make([]string, 0, len(permissionSet))
	for permCode := range permissionSet {
		permissions = append(permissions, permCode)
	}

	// 设置缓存
	return p.cache.SetUserPermissions(ctx, userID, permissions, 0)
}

// preloadRolePermissions 预加载角色权限
func (p *AsyncCachePreloader) preloadRolePermissions(ctx context.Context, roleID string) error {
	if !p.config.Strategy.PreloadRolePermissions {
		return nil
	}

	roleIDObj, err := domain.NewRoleIDFromString(roleID)
	if err != nil {
		return fmt.Errorf("invalid role ID: %w", err)
	}

	// 获取角色权限
	permissions, err := p.repository.FindRolePermissions(ctx, roleIDObj)
	if err != nil {
		return fmt.Errorf("failed to find role permissions: %w", err)
	}

	// 转换为权限代码
	permissionCodes := make([]string, len(permissions))
	for i, perm := range permissions {
		permissionCodes[i] = perm.Code().Value()
	}

	// 设置缓存
	return p.cache.SetRolePermissions(ctx, roleID, permissionCodes, 0)
}

// preloadUserRoles 预加载用户角色
func (p *AsyncCachePreloader) preloadUserRoles(ctx context.Context, userID string) error {
	if !p.config.Strategy.PreloadUserRoles {
		return nil
	}

	userIDObj, err := domain.NewUserIDFromString(userID)
	if err != nil {
		return fmt.Errorf("invalid user ID: %w", err)
	}

	// 获取用户角色
	userRoles, err := p.repository.FindActiveUserRoles(ctx, userIDObj)
	if err != nil {
		return fmt.Errorf("failed to find user roles: %w", err)
	}

	// 转换为角色ID
	roleIDs := make([]string, len(userRoles))
	for i, userRole := range userRoles {
		roleIDs[i] = userRole.RoleID().String()
	}

	// 设置缓存
	return p.cache.SetUserRoles(ctx, userID, roleIDs, 0)
}

// preloadPermissionChecks 预加载权限检查
func (p *AsyncCachePreloader) preloadPermissionChecks(ctx context.Context, userID string) error {
	if !p.config.Strategy.PreloadCommonPermissionChecks {
		return nil
	}

	// 获取用户权限
	permissions, err := p.cache.GetUserPermissions(ctx, userID)
	if err != nil {
		// 如果缓存中没有，先预加载用户权限
		if err = p.preloadUserPermissions(ctx, userID); err != nil {
			return fmt.Errorf("failed to preload user permissions: %w", err)
		}
		
		permissions, err = p.cache.GetUserPermissions(ctx, userID)
		if err != nil {
			return fmt.Errorf("failed to get user permissions after preload: %w", err)
		}
	}

	// 批量设置权限检查缓存
	permissionChecks := make(map[string]bool)
	for _, perm := range permissions {
		permissionChecks[perm] = true
	}

	return p.cache.BatchSetPermissionChecks(ctx, userID, permissionChecks, 0)
}

// preloadBatch 批量预加载
func (p *AsyncCachePreloader) preloadBatch(ctx context.Context) error {
	// 预加载活跃用户
	activeUsers, err := p.repository.GetActiveUsers(ctx, p.config.BatchSize)
	if err != nil {
		return fmt.Errorf("failed to get active users: %w", err)
	}

	for _, userRole := range activeUsers {
		userID := userRole.UserID().String()
		
		// 预加载用户相关数据
		if err = p.preloadUserPermissions(ctx, userID); err != nil {
			log.Printf("Failed to preload user permissions for %s: %v", userID, err)
		}
		
		if err = p.preloadUserRoles(ctx, userID); err != nil {
			log.Printf("Failed to preload user roles for %s: %v", userID, err)
		}
		
		if err = p.preloadPermissionChecks(ctx, userID); err != nil {
			log.Printf("Failed to preload permission checks for %s: %v", userID, err)
		}
	}

	// 预加载常用角色
	commonRoles, err := p.repository.GetCommonRoles(ctx, p.config.BatchSize)
	if err != nil {
		return fmt.Errorf("failed to get common roles: %w", err)
	}

	for _, role := range commonRoles {
		roleID := role.RoleID().String()
		
		if err = p.preloadRolePermissions(ctx, roleID); err != nil {
			log.Printf("Failed to preload role permissions for %s: %v", roleID, err)
		}
	}

	return nil
}

// periodicWarmup 定期预热
func (p *AsyncCachePreloader) periodicWarmup(ctx context.Context) {
	defer p.wg.Done()
	
	ticker := time.NewTicker(p.config.WarmupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-p.stopChan:
			return
		case <-ticker.C:
			// 提交批量预加载任务
			task := PreloadTask{
				Type:     PreloadBatch,
				Priority: 1,
				Context:  ctx,
			}
			
			select {
			case p.preloadQueue <- task:
				log.Printf("Periodic warmup task submitted")
			default:
				log.Printf("Preload queue is full, skipping periodic warmup")
			}
		}
	}
}

// SubmitPreloadTask 提交预加载任务
func (p *AsyncCachePreloader) SubmitPreloadTask(task PreloadTask) error {
	if !p.config.EnablePreload {
		return nil
	}

	select {
	case p.preloadQueue <- task:
		return nil
	default:
		return fmt.Errorf("preload queue is full")
	}
}

// PreloadUserData 预加载用户数据
func (p *AsyncCachePreloader) PreloadUserData(ctx context.Context, userID string) error {
	tasks := []PreloadTask{
		{Type: PreloadUserPermissions, UserID: userID, Priority: 2, Context: ctx},
		{Type: PreloadUserRoles, UserID: userID, Priority: 2, Context: ctx},
		{Type: PreloadPermissionChecks, UserID: userID, Priority: 1, Context: ctx},
	}

	for _, task := range tasks {
		if err := p.SubmitPreloadTask(task); err != nil {
			return fmt.Errorf("failed to submit preload task: %w", err)
		}
	}

	return nil
}

// PreloadRoleData 预加载角色数据
func (p *AsyncCachePreloader) PreloadRoleData(ctx context.Context, roleID string) error {
	task := PreloadTask{
		Type:     PreloadRolePermissions,
		RoleID:   roleID,
		Priority: 2,
		Context:  ctx,
	}

	return p.SubmitPreloadTask(task)
}

// SmartPreload 智能预加载
func (p *AsyncCachePreloader) SmartPreload(ctx context.Context, userID string, recentPermissions []string) error {
	if !p.config.Strategy.EnableSmartPrediction {
		return p.PreloadUserData(ctx, userID)
	}

	// 基于最近使用的权限，预测可能需要的其他权限
	predictedPermissions := p.predictRelatedPermissions(recentPermissions)
	
	// 预加载用户基础数据
	if err := p.PreloadUserData(ctx, userID); err != nil {
		return err
	}

	// 预加载预测的权限检查
	permissionChecks := make(map[string]bool)
	for _, perm := range predictedPermissions {
		permissionChecks[perm] = true // 这里简化处理，实际应该查询数据库
	}

	return p.cache.BatchSetPermissionChecks(ctx, userID, permissionChecks, 5*time.Minute)
}

// predictRelatedPermissions 预测相关权限
func (p *AsyncCachePreloader) predictRelatedPermissions(recentPermissions []string) []string {
	// 简单的权限关联预测逻辑
	// 实际应用中可以使用机器学习或规则引擎
	relatedPermissions := make(map[string]bool)
	
	for _, perm := range recentPermissions {
		// 基于权限前缀预测相关权限
		if len(perm) > 0 {
			prefix := perm
			if idx := len(perm) - 1; idx > 0 && perm[idx] != ':' {
				// 找到最后一个冒号前的部分作为前缀
				for i := idx; i >= 0; i-- {
					if perm[i] == ':' {
						prefix = perm[:i]
						break
					}
				}
			}
			
			// 添加同前缀的常见权限
			commonSuffixes := []string{":read", ":write", ":delete", ":update", ":list"}
			for _, suffix := range commonSuffixes {
				relatedPermissions[prefix+suffix] = true
			}
		}
	}

	// 转换为切片
	result := make([]string, 0, len(relatedPermissions))
	for perm := range relatedPermissions {
		result = append(result, perm)
	}

	return result
}

// GetStats 获取预加载统计信息
func (p *AsyncCachePreloader) GetStats() map[string]interface{} {
	p.mu.RLock()
	defer p.mu.RUnlock()

	return map[string]interface{}{
		"preload_count":     p.preloadCount,
		"success_count":     p.successCount,
		"failure_count":     p.failureCount,
		"avg_preload_time":  p.avgPreloadTime,
		"queue_length":      len(p.preloadQueue),
		"queue_capacity":    cap(p.preloadQueue),
		"config":            p.config,
	}
}

// GetQueueStatus 获取队列状态
func (p *AsyncCachePreloader) GetQueueStatus() map[string]interface{} {
	return map[string]interface{}{
		"queue_length":   len(p.preloadQueue),
		"queue_capacity": cap(p.preloadQueue),
		"is_full":        len(p.preloadQueue) == cap(p.preloadQueue),
	}
}