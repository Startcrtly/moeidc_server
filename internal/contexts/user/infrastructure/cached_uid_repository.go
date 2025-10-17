package infrastructure

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"moeserver/internal/contexts/user/domain"
	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/logging"
)

// CachedUIDMappingRepository 带缓存的UID映射仓储
type CachedUIDMappingRepository struct {
	baseRepo domain.UIDMappingRepository
	cache    infrastructure.Cache
	logger   logging.Logger
	ttl      time.Duration
}

// NewCachedUIDMappingRepository 创建带缓存的UID映射仓储
func NewCachedUIDMappingRepository(
	baseRepo domain.UIDMappingRepository,
	cache infrastructure.Cache,
	logger logging.Logger,
) *CachedUIDMappingRepository {
	return &CachedUIDMappingRepository{
		baseRepo: baseRepo,
		cache:    cache,
		logger:   logger,
		ttl:      15 * time.Minute, // 默认缓存15分钟
	}
}

// GenerateUID 为用户生成UID
func (r *CachedUIDMappingRepository) GenerateUID(userUUID string) (*domain.UID, error) {
	// 生成UID不使用缓存，直接调用基础仓储
	uid, err := r.baseRepo.GenerateUID(userUUID)
	if err != nil {
		return nil, err
	}

	// 生成成功后更新缓存
	r.updateCache(userUUID, uid)

	return uid, nil
}

// GetUUIDByUID 通过UID获取UUID
func (r *CachedUIDMappingRepository) GetUUIDByUID(uid *domain.UID) (string, error) {
	ctx := context.Background()
	cacheKey := r.getUIDToUUIDCacheKey(uid.Value())

	// 先从缓存获取
	if cachedValue, err := r.cache.Get(ctx, cacheKey); err == nil {
		if cachedUUID, ok := cachedValue.(string); ok && cachedUUID != "" {
			r.logger.Debug("从缓存获取UUID", logging.NewField("uid", uid.Value()), logging.NewField("uuid", cachedUUID))
			return cachedUUID, nil
		}
	}

	// 缓存未命中，从数据库获取
	userUUID, err := r.baseRepo.GetUUIDByUID(uid)
	if err != nil {
		return "", err
	}

	// 更新缓存
	r.cache.Set(ctx, cacheKey, userUUID, r.ttl)
	r.cache.Set(ctx, r.getUUIDToUIDCacheKey(userUUID), strconv.FormatInt(uid.Value(), 10), r.ttl)

	return userUUID, nil
}

// GetUIDByUUID 通过UUID获取UID
func (r *CachedUIDMappingRepository) GetUIDByUUID(userUUID string) (*domain.UID, error) {
	ctx := context.Background()
	cacheKey := r.getUUIDToUIDCacheKey(userUUID)

	// 先从缓存获取
	if cachedValue, err := r.cache.Get(ctx, cacheKey); err == nil {
		if cachedUID, ok := cachedValue.(string); ok && cachedUID != "" {
			if uidValue, err := strconv.ParseInt(cachedUID, 10, 64); err == nil {
				if uid, err := domain.NewUID(uidValue); err == nil {
					r.logger.Debug("从缓存获取UID", logging.NewField("user_uuid", userUUID), logging.NewField("uid", uidValue))
					return uid, nil
				}
			}
		}
	}

	// 缓存未命中，从数据库获取
	uid, err := r.baseRepo.GetUIDByUUID(userUUID)
	if err != nil {
		return nil, err
	}

	// 更新缓存
	r.updateCache(userUUID, uid)

	return uid, nil
}

// GetOrCreateUIDByUUID 获取或创建UID
func (r *CachedUIDMappingRepository) GetOrCreateUIDByUUID(userUUID string) (*domain.UID, error) {
	// 先尝试从缓存或数据库获取
	if uid, err := r.GetUIDByUUID(userUUID); err == nil {
		return uid, nil
	}

	// 如果不存在，则生成新的UID
	return r.GenerateUID(userUUID)
}

// BatchGenerateUIDs 批量生成UID
func (r *CachedUIDMappingRepository) BatchGenerateUIDs(userUUIDs []string) (map[string]*domain.UID, error) {
	// 批量操作直接调用基础仓储
	uidMap, err := r.baseRepo.BatchGenerateUIDs(userUUIDs)
	if err != nil {
		return nil, err
	}

	// 批量更新缓存
	ctx := context.Background()
	for userUUID, uid := range uidMap {
		r.cache.Set(ctx, r.getUUIDToUIDCacheKey(userUUID), strconv.FormatInt(uid.Value(), 10), r.ttl)
		r.cache.Set(ctx, r.getUIDToUUIDCacheKey(uid.Value()), userUUID, r.ttl)
	}

	return uidMap, nil
}

// Save 保存UID映射
func (r *CachedUIDMappingRepository) Save(mapping *domain.UIDMapping) error {
	err := r.baseRepo.Save(mapping)
	if err != nil {
		return err
	}

	// 保存成功后更新缓存
	r.updateCache(mapping.UserUUID(), mapping.UID())

	return nil
}

// FindByUID 通过UID查找映射
func (r *CachedUIDMappingRepository) FindByUID(uid *domain.UID) (*domain.UIDMapping, error) {
	// 查找操作不使用缓存，直接调用基础仓储
	return r.baseRepo.FindByUID(uid)
}

// FindByUserUUID 通过用户UUID查找映射
func (r *CachedUIDMappingRepository) FindByUserUUID(userUUID string) (*domain.UIDMapping, error) {
	// 查找操作不使用缓存，直接调用基础仓储
	return r.baseRepo.FindByUserUUID(userUUID)
}

// ExistsByUID 检查UID是否存在
func (r *CachedUIDMappingRepository) ExistsByUID(uid *domain.UID) (bool, error) {
	ctx := context.Background()
	cacheKey := r.getUIDExistsCacheKey(uid.Value())

	// 先从缓存获取
	if cachedValue, err := r.cache.Get(ctx, cacheKey); err == nil {
		if cachedExists, ok := cachedValue.(string); ok && cachedExists != "" {
			exists := cachedExists == "true"
			r.logger.Debug("从缓存获取UID存在性", logging.NewField("uid", uid.Value()), logging.NewField("exists", exists))
			return exists, nil
		}
	}

	// 缓存未命中，从数据库获取
	exists, err := r.baseRepo.ExistsByUID(uid)
	if err != nil {
		return false, err
	}

	// 更新缓存
	existsStr := "false"
	if exists {
		existsStr = "true"
	}
	r.cache.Set(ctx, cacheKey, existsStr, r.ttl)

	return exists, nil
}

// ExistsByUserUUID 检查用户UUID是否已有映射
func (r *CachedUIDMappingRepository) ExistsByUserUUID(userUUID string) (bool, error) {
	ctx := context.Background()
	cacheKey := r.getUUIDExistsCacheKey(userUUID)

	// 先从缓存获取
	if cachedValue, err := r.cache.Get(ctx, cacheKey); err == nil {
		if cachedExists, ok := cachedValue.(string); ok && cachedExists != "" {
			exists := cachedExists == "true"
			r.logger.Debug("从缓存获取UUID映射存在性", logging.NewField("user_uuid", userUUID), logging.NewField("exists", exists))
			return exists, nil
		}
	}

	// 缓存未命中，从数据库获取
	exists, err := r.baseRepo.ExistsByUserUUID(userUUID)
	if err != nil {
		return false, err
	}

	// 更新缓存
	existsStr := "false"
	if exists {
		existsStr = "true"
	}
	r.cache.Set(ctx, cacheKey, existsStr, r.ttl)

	return exists, nil
}

// updateCache 更新缓存
func (r *CachedUIDMappingRepository) updateCache(userUUID string, uid *domain.UID) {
	ctx := context.Background()
	r.cache.Set(ctx, r.getUUIDToUIDCacheKey(userUUID), strconv.FormatInt(uid.Value(), 10), r.ttl)
	r.cache.Set(ctx, r.getUIDToUUIDCacheKey(uid.Value()), userUUID, r.ttl)
	r.cache.Set(ctx, r.getUIDExistsCacheKey(uid.Value()), "true", r.ttl)
	r.cache.Set(ctx, r.getUUIDExistsCacheKey(userUUID), "true", r.ttl)
}

// 缓存键生成方法
func (r *CachedUIDMappingRepository) getUUIDToUIDCacheKey(userUUID string) string {
	return fmt.Sprintf("uid_mapping:uuid_to_uid:%s", userUUID)
}

func (r *CachedUIDMappingRepository) getUIDToUUIDCacheKey(uid int64) string {
	return fmt.Sprintf("uid_mapping:uid_to_uuid:%d", uid)
}

func (r *CachedUIDMappingRepository) getUIDExistsCacheKey(uid int64) string {
	return fmt.Sprintf("uid_mapping:uid_exists:%d", uid)
}

func (r *CachedUIDMappingRepository) getUUIDExistsCacheKey(userUUID string) string {
	return fmt.Sprintf("uid_mapping:uuid_exists:%s", userUUID)
}

// InvalidateCache 使缓存失效
func (r *CachedUIDMappingRepository) InvalidateCache(userUUID string, uid *domain.UID) error {
	ctx := context.Background()

	keys := []string{
		r.getUUIDToUIDCacheKey(userUUID),
		r.getUIDToUUIDCacheKey(uid.Value()),
		r.getUIDExistsCacheKey(uid.Value()),
		r.getUUIDExistsCacheKey(userUUID),
	}

	for _, key := range keys {
		if err := r.cache.Delete(ctx, key); err != nil {
			r.logger.Warn("删除缓存键失败", logging.NewField("key", key), logging.NewField("error", err))
		}
	}

	return nil
}
