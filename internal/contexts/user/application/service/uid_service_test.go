package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"moeserver/internal/contexts/user/domain"
	"moeserver/shared/infrastructure/logging"
)

// MockUIDMappingRepository 模拟UID映射仓储
type MockUIDMappingRepository struct {
	mappings map[string]*domain.UID
	counter  int64
}

// NewMockUIDMappingRepository 创建模拟仓储
func NewMockUIDMappingRepository() *MockUIDMappingRepository {
	return &MockUIDMappingRepository{
		mappings: make(map[string]*domain.UID),
		counter:  0,
	}
}

// GenerateUID 生成UID
func (m *MockUIDMappingRepository) GenerateUID(userUUID string) (*domain.UID, error) {
	if uid, exists := m.mappings[userUUID]; exists {
		return uid, nil
	}

	m.counter++
	uid, err := domain.NewUID(m.counter)
	if err != nil {
		return nil, err
	}

	m.mappings[userUUID] = uid
	return uid, nil
}

// GetUUIDByUID 通过UID获取UUID
func (m *MockUIDMappingRepository) GetUUIDByUID(uid *domain.UID) (string, error) {
	for userUUID, mappedUID := range m.mappings {
		if mappedUID.Equals(uid) {
			return userUUID, nil
		}
	}
	return "", fmt.Errorf("UID不存在")
}

// GetUIDByUUID 通过UUID获取UID
func (m *MockUIDMappingRepository) GetUIDByUUID(userUUID string) (*domain.UID, error) {
	if uid, exists := m.mappings[userUUID]; exists {
		return uid, nil
	}
	return nil, fmt.Errorf("用户UUID不存在映射")
}

// GetOrCreateUIDByUUID 获取或创建UID
func (m *MockUIDMappingRepository) GetOrCreateUIDByUUID(userUUID string) (*domain.UID, error) {
	return m.GenerateUID(userUUID)
}

// BatchGenerateUIDs 批量生成UID
func (m *MockUIDMappingRepository) BatchGenerateUIDs(userUUIDs []string) (map[string]*domain.UID, error) {
	result := make(map[string]*domain.UID)
	for _, userUUID := range userUUIDs {
		uid, err := m.GenerateUID(userUUID)
		if err != nil {
			continue
		}
		result[userUUID] = uid
	}
	return result, nil
}

// Save 保存UID映射
func (m *MockUIDMappingRepository) Save(mapping *domain.UIDMapping) error {
	m.mappings[mapping.UserUUID()] = mapping.UID()
	return nil
}

// FindByUID 通过UID查找映射
func (m *MockUIDMappingRepository) FindByUID(uid *domain.UID) (*domain.UIDMapping, error) {
	userUUID, err := m.GetUUIDByUID(uid)
	if err != nil {
		return nil, err
	}
	return domain.ReconstructUIDMapping("test-id", uid, userUUID), nil
}

// FindByUserUUID 通过用户UUID查找映射
func (m *MockUIDMappingRepository) FindByUserUUID(userUUID string) (*domain.UIDMapping, error) {
	uid, err := m.GetUIDByUUID(userUUID)
	if err != nil {
		return nil, err
	}
	return domain.ReconstructUIDMapping("test-id", uid, userUUID), nil
}

// ExistsByUID 检查UID是否存在
func (m *MockUIDMappingRepository) ExistsByUID(uid *domain.UID) (bool, error) {
	_, err := m.GetUUIDByUID(uid)
	return err == nil, nil
}

// ExistsByUserUUID 检查用户UUID是否已有映射
func (m *MockUIDMappingRepository) ExistsByUserUUID(userUUID string) (bool, error) {
	_, exists := m.mappings[userUUID]
	return exists, nil
}

// MockCache 模拟缓存
type MockCache struct {
	data map[string]interface{}
}

// NewMockCache 创建模拟缓存
func NewMockCache() *MockCache {
	return &MockCache{
		data: make(map[string]interface{}),
	}
}

// Get 获取缓存值
func (m *MockCache) Get(ctx context.Context, key string) (interface{}, error) {
	if value, exists := m.data[key]; exists {
		return value, nil
	}
	return nil, fmt.Errorf("缓存键不存在")
}

// Set 设置缓存值
func (m *MockCache) Set(ctx context.Context, key string, value interface{}, ttl time.Duration) error {
	m.data[key] = value
	return nil
}

// Delete 删除缓存值
func (m *MockCache) Delete(ctx context.Context, key string) error {
	delete(m.data, key)
	return nil
}

// Exists 检查键是否存在
func (m *MockCache) Exists(ctx context.Context, key string) (bool, error) {
	_, exists := m.data[key]
	return exists, nil
}

// Keys 获取匹配模式的键
func (m *MockCache) Keys(ctx context.Context, pattern string) ([]string, error) {
	var keys []string
	for key := range m.data {
		keys = append(keys, key)
	}
	return keys, nil
}

// Clear 清空缓存
func (m *MockCache) Clear(ctx context.Context) error {
	m.data = make(map[string]interface{})
	return nil
}

// MockLogger 模拟日志记录器
type MockLogger struct{}

func (m *MockLogger) Debug(msg string, fields ...logging.Field)      {}
func (m *MockLogger) Info(msg string, fields ...logging.Field)       {}
func (m *MockLogger) Warn(msg string, fields ...logging.Field)       {}
func (m *MockLogger) Error(msg string, fields ...logging.Field)      {}
func (m *MockLogger) With(fields ...logging.Field) logging.Logger    { return m }
func (m *MockLogger) WithContext(ctx context.Context) logging.Logger { return m }

// TestUIDService_GenerateUID 测试UID生成
func TestUIDService_GenerateUID(t *testing.T) {
	repo := NewMockUIDMappingRepository()
	cache := NewMockCache()
	logger := &MockLogger{}

	service := NewUIDService(repo, cache, logger)

	ctx := context.Background()
	userUUID := "test-user-uuid-1"

	// 测试生成UID
	uid, err := service.GenerateUID(ctx, userUUID)
	if err != nil {
		t.Fatalf("生成UID失败: %v", err)
	}

	if uid.Value() != 1 {
		t.Errorf("期望UID为1，实际为%d", uid.Value())
	}

	// 测试重复生成相同UID
	uid2, err := service.GenerateUID(ctx, userUUID)
	if err != nil {
		t.Fatalf("重复生成UID失败: %v", err)
	}

	if uid2.Value() != uid.Value() {
		t.Errorf("重复生成的UID应该相同，期望%d，实际%d", uid.Value(), uid2.Value())
	}
}

// TestUIDService_GetUUIDByUID 测试通过UID获取UUID
func TestUIDService_GetUUIDByUID(t *testing.T) {
	repo := NewMockUIDMappingRepository()
	cache := NewMockCache()
	logger := &MockLogger{}

	service := NewUIDService(repo, cache, logger)

	ctx := context.Background()
	userUUID := "test-user-uuid-2"

	// 先生成UID
	uid, err := service.GenerateUID(ctx, userUUID)
	if err != nil {
		t.Fatalf("生成UID失败: %v", err)
	}

	// 通过UID获取UUID
	retrievedUUID, err := service.GetUUIDByUID(ctx, uid)
	if err != nil {
		t.Fatalf("通过UID获取UUID失败: %v", err)
	}

	if retrievedUUID != userUUID {
		t.Errorf("期望UUID为%s，实际为%s", userUUID, retrievedUUID)
	}
}

// TestUIDService_GetUIDByUUID 测试通过UUID获取UID
func TestUIDService_GetUIDByUUID(t *testing.T) {
	repo := NewMockUIDMappingRepository()
	cache := NewMockCache()
	logger := &MockLogger{}

	service := NewUIDService(repo, cache, logger)

	ctx := context.Background()
	userUUID := "test-user-uuid-3"

	// 先生成UID
	originalUID, err := service.GenerateUID(ctx, userUUID)
	if err != nil {
		t.Fatalf("生成UID失败: %v", err)
	}

	// 通过UUID获取UID
	retrievedUID, err := service.GetUIDByUUID(ctx, userUUID)
	if err != nil {
		t.Fatalf("通过UUID获取UID失败: %v", err)
	}

	if retrievedUID.Value() != originalUID.Value() {
		t.Errorf("期望UID为%d，实际为%d", originalUID.Value(), retrievedUID.Value())
	}
}

// TestUIDService_BatchGenerateUIDs 测试批量生成UID
func TestUIDService_BatchGenerateUIDs(t *testing.T) {
	repo := NewMockUIDMappingRepository()
	cache := NewMockCache()
	logger := &MockLogger{}

	service := NewUIDService(repo, cache, logger)

	ctx := context.Background()
	userUUIDs := []string{
		"test-user-uuid-4",
		"test-user-uuid-5",
		"test-user-uuid-6",
	}

	// 批量生成UID
	uidMap, err := service.BatchGenerateUIDs(ctx, userUUIDs)
	if err != nil {
		t.Fatalf("批量生成UID失败: %v", err)
	}

	if len(uidMap) != len(userUUIDs) {
		t.Errorf("期望生成%d个UID，实际生成%d个", len(userUUIDs), len(uidMap))
	}

	// 验证每个UUID都有对应的UID
	for _, userUUID := range userUUIDs {
		if uid, exists := uidMap[userUUID]; !exists {
			t.Errorf("用户UUID %s 没有生成UID", userUUID)
		} else if uid.Value() <= 0 {
			t.Errorf("用户UUID %s 生成的UID无效: %d", userUUID, uid.Value())
		}
	}
}
