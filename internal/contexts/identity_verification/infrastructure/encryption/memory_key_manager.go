package encryption

import (
	"context"
	"crypto/rand"
	"fmt"
	"moeserver/shared/domain"
	"sync"
)

// MemoryKeyManager 内存密钥管理器（用于开发和测试）
type MemoryKeyManager struct {
	keys           map[int][]byte
	currentVersion int
	mutex          sync.RWMutex
}

// NewMemoryKeyManager 创建内存密钥管理器
func NewMemoryKeyManager() *MemoryKeyManager {
	km := &MemoryKeyManager{
		keys:           make(map[int][]byte),
		currentVersion: 0,
		mutex:          sync.RWMutex{},
	}
	
	// 创建初始密钥
	_, _ = km.CreateNewKey(context.Background())
	
	return km
}

// GetKey 根据版本获取密钥
func (km *MemoryKeyManager) GetKey(ctx context.Context, version int) ([]byte, error) {
	km.mutex.RLock()
	defer km.mutex.RUnlock()
	
	key, exists := km.keys[version]
	if !exists {
		return nil, domain.NewNotFoundError(fmt.Sprintf("key version %d", version))
	}
	
	// 返回密钥副本以防止外部修改
	keyCopy := make([]byte, len(key))
	copy(keyCopy, key)
	
	return keyCopy, nil
}

// GetCurrentKey 获取当前密钥
func (km *MemoryKeyManager) GetCurrentKey(ctx context.Context) ([]byte, error) {
	km.mutex.RLock()
	defer km.mutex.RUnlock()
	
	if km.currentVersion == 0 {
		return nil, domain.NewInvalidStateError("no current key available")
	}
	
	return km.GetKey(ctx, km.currentVersion)
}

// GetCurrentVersion 获取当前密钥版本
func (km *MemoryKeyManager) GetCurrentVersion(ctx context.Context) (int, error) {
	km.mutex.RLock()
	defer km.mutex.RUnlock()
	
	if km.currentVersion == 0 {
		return 0, domain.NewInvalidStateError("no current key version available")
	}
	
	return km.currentVersion, nil
}

// CreateNewKey 创建新密钥
func (km *MemoryKeyManager) CreateNewKey(ctx context.Context) (version int, err error) {
	km.mutex.Lock()
	defer km.mutex.Unlock()
	
	// 生成新的32字节密钥（AES-256）
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return 0, fmt.Errorf("failed to generate random key: %w", err)
	}
	
	// 递增版本号
	newVersion := km.currentVersion + 1
	
	// 存储密钥
	km.keys[newVersion] = key
	km.currentVersion = newVersion
	
	return newVersion, nil
}

// IsValidVersion 检查版本是否有效
func (km *MemoryKeyManager) IsValidVersion(ctx context.Context, version int) (bool, error) {
	km.mutex.RLock()
	defer km.mutex.RUnlock()
	
	_, exists := km.keys[version]
	return exists, nil
}

// GetAllVersions 获取所有可用的密钥版本（用于管理和调试）
func (km *MemoryKeyManager) GetAllVersions(ctx context.Context) ([]int, error) {
	km.mutex.RLock()
	defer km.mutex.RUnlock()
	
	versions := make([]int, 0, len(km.keys))
	for version := range km.keys {
		versions = append(versions, version)
	}
	
	return versions, nil
}

// DeleteKey 删除指定版本的密钥（谨慎使用）
func (km *MemoryKeyManager) DeleteKey(ctx context.Context, version int) error {
	km.mutex.Lock()
	defer km.mutex.Unlock()
	
	if version == km.currentVersion {
		return domain.NewBusinessRuleError("cannot delete current key version")
	}
	
	if _, exists := km.keys[version]; !exists {
		return domain.NewNotFoundError(fmt.Sprintf("key version %d", version))
	}
	
	// 清零密钥内容（安全删除）
	key := km.keys[version]
	for i := range key {
		key[i] = 0
	}
	
	delete(km.keys, version)
	
	return nil
}