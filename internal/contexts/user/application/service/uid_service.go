package service

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"moeserver/internal/contexts/user/domain"
	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/logging"
)

// UIDService UID管理服务
type UIDService struct {
	repo        domain.UIDMappingRepository
	cache       infrastructure.Cache
	logger      logging.Logger
	counter     *atomic.Int64
	counterLock sync.RWMutex
}

// NewUIDService 创建UID服务
func NewUIDService(
	repo domain.UIDMappingRepository,
	cache infrastructure.Cache,
	logger logging.Logger,
) *UIDService {
	service := &UIDService{
		repo:    repo,
		cache:   cache,
		logger:  logger,
		counter: &atomic.Int64{},
	}

	// 初始化计数器
	service.initializeCounter()

	return service
}

// initializeCounter 初始化原子计数器
func (s *UIDService) initializeCounter() {
	// 这里可以从数据库获取当前最大UID值来初始化计数器
	// 为了简化，我们让数据库的BIGSERIAL处理唯一性
	s.counter.Store(0)
}

// GenerateUID 为用户生成UID
func (s *UIDService) GenerateUID(ctx context.Context, userUUID string) (*domain.UID, error) {
	if userUUID == "" {
		return nil, fmt.Errorf("用户UUID不能为空")
	}

	s.logger.Info("生成UID", logging.NewField("user_uuid", userUUID))

	// 检查是否已存在映射
	if existingUID, err := s.repo.GetUIDByUUID(userUUID); err == nil && existingUID != nil {
		s.logger.Info("用户已存在UID映射", logging.NewField("user_uuid", userUUID), logging.NewField("uid", existingUID.Value()))
		return existingUID, nil
	}

	// 生成新的UID
	uid, err := s.repo.GenerateUID(userUUID)
	if err != nil {
		s.logger.Error("生成UID失败", logging.NewField("user_uuid", userUUID), logging.NewField("error", err))
		return nil, fmt.Errorf("生成UID失败: %w", err)
	}

	// 更新缓存
	s.updateCache(userUUID, uid)

	s.logger.Info("成功生成UID", logging.NewField("user_uuid", userUUID), logging.NewField("uid", uid.Value()))
	return uid, nil
}

// GetUUIDByUID 通过UID获取UUID
func (s *UIDService) GetUUIDByUID(ctx context.Context, uid *domain.UID) (string, error) {
	if uid == nil {
		return "", fmt.Errorf("UID不能为空")
	}

	// 先从缓存查询
	cacheKey := fmt.Sprintf("uid_to_uuid:%d", uid.Value())
	if cachedValue, err := s.cache.Get(ctx, cacheKey); err == nil {
		if cachedUUID, ok := cachedValue.(string); ok && cachedUUID != "" {
			s.logger.Debug("从缓存获取UUID", logging.NewField("uid", uid.Value()), logging.NewField("uuid", cachedUUID))
			return cachedUUID, nil
		}
	}

	// 从数据库查询
	userUUID, err := s.repo.GetUUIDByUID(uid)
	if err != nil {
		s.logger.Error("通过UID获取UUID失败", logging.NewField("uid", uid.Value()), logging.NewField("error", err))
		return "", fmt.Errorf("通过UID获取UUID失败: %w", err)
	}

	// 更新缓存
	s.cache.Set(ctx, cacheKey, userUUID, 15*time.Minute)
	s.cache.Set(ctx, fmt.Sprintf("uuid_to_uid:%s", userUUID), uid.String(), 15*time.Minute)

	s.logger.Debug("成功获取UUID", logging.NewField("uid", uid.Value()), logging.NewField("uuid", userUUID))
	return userUUID, nil
}

// GetUIDByUUID 通过UUID获取UID
func (s *UIDService) GetUIDByUUID(ctx context.Context, userUUID string) (*domain.UID, error) {
	if userUUID == "" {
		return nil, fmt.Errorf("用户UUID不能为空")
	}

	// 先从缓存查询
	cacheKey := fmt.Sprintf("uuid_to_uid:%s", userUUID)
	if cachedValue, err := s.cache.Get(ctx, cacheKey); err == nil {
		if cachedUID, ok := cachedValue.(string); ok && cachedUID != "" {
			if uid, err := domain.NewUID(parseInt64(cachedUID)); err == nil {
				s.logger.Debug("从缓存获取UID", logging.NewField("uuid", userUUID), logging.NewField("uid", uid.Value()))
				return uid, nil
			}
		}
	}

	// 从数据库查询
	uid, err := s.repo.GetUIDByUUID(userUUID)
	if err != nil {
		s.logger.Error("通过UUID获取UID失败", logging.NewField("uuid", userUUID), logging.NewField("error", err))
		return nil, fmt.Errorf("通过UUID获取UID失败: %w", err)
	}

	// 更新缓存
	s.updateCache(userUUID, uid)

	s.logger.Debug("成功获取UID", logging.NewField("uuid", userUUID), logging.NewField("uid", uid.Value()))
	return uid, nil
}

// GetOrCreateUIDByUUID 获取或创建UID
func (s *UIDService) GetOrCreateUIDByUUID(ctx context.Context, userUUID string) (*domain.UID, error) {
	if userUUID == "" {
		return nil, fmt.Errorf("用户UUID不能为空")
	}

	// 先尝试获取现有UID
	if uid, err := s.GetUIDByUUID(ctx, userUUID); err == nil {
		return uid, nil
	}

	// 如果不存在，则生成新的UID
	return s.GenerateUID(ctx, userUUID)
}

// BatchGenerateUIDs 批量生成UID
func (s *UIDService) BatchGenerateUIDs(ctx context.Context, userUUIDs []string) (map[string]*domain.UID, error) {
	if len(userUUIDs) == 0 {
		return make(map[string]*domain.UID), nil
	}

	s.logger.Info("批量生成UID", logging.NewField("count", len(userUUIDs)))

	// 调用仓储的批量生成方法
	uidMap, err := s.repo.BatchGenerateUIDs(userUUIDs)
	if err != nil {
		s.logger.Error("批量生成UID失败", logging.NewField("error", err))
		return nil, fmt.Errorf("批量生成UID失败: %w", err)
	}

	// 批量更新缓存
	for userUUID, uid := range uidMap {
		s.updateCache(userUUID, uid)
	}

	s.logger.Info("成功批量生成UID", logging.NewField("count", len(uidMap)))
	return uidMap, nil
}

// ValidateUID 验证UID的有效性
func (s *UIDService) ValidateUID(ctx context.Context, uid *domain.UID) error {
	if uid == nil {
		return fmt.Errorf("UID不能为空")
	}

	exists, err := s.repo.ExistsByUID(uid)
	if err != nil {
		return fmt.Errorf("验证UID失败: %w", err)
	}

	if !exists {
		return fmt.Errorf("UID不存在: %d", uid.Value())
	}

	return nil
}

// IsUIDAvailable 检查UID是否可用（未被使用）
func (s *UIDService) IsUIDAvailable(ctx context.Context, uid *domain.UID) (bool, error) {
	if uid == nil {
		return false, fmt.Errorf("UID不能为空")
	}

	exists, err := s.repo.ExistsByUID(uid)
	if err != nil {
		return false, fmt.Errorf("检查UID可用性失败: %w", err)
	}

	return !exists, nil
}

// GetUIDStats 获取UID统计信息
func (s *UIDService) GetUIDStats(ctx context.Context) (map[string]interface{}, error) {
	// 这里可以实现统计逻辑，比如总UID数量、最大UID值等
	stats := map[string]interface{}{
		"service_status": "active",
		"counter_value":  s.counter.Load(),
	}

	return stats, nil
}

// updateCache 更新缓存
func (s *UIDService) updateCache(userUUID string, uid *domain.UID) {
	ctx := context.Background()
	s.cache.Set(ctx, fmt.Sprintf("uuid_to_uid:%s", userUUID), uid.String(), 15*time.Minute)
	s.cache.Set(ctx, fmt.Sprintf("uid_to_uuid:%d", uid.Value()), userUUID, 15*time.Minute)
}

// parseInt64 解析字符串为int64
func parseInt64(s string) int64 {
	// 简化实现，实际应该处理错误
	var result int64
	fmt.Sscanf(s, "%d", &result)
	return result
}
