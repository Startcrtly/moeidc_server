package encryption

import (
	"context"
	"crypto/rand"
	"fmt"
	"moeserver/shared/domain"
	"sync"
	"time"

	"gorm.io/gorm"
)

// DatabaseKeyManager 数据库密钥管理器（生产环境使用）
type DatabaseKeyManager struct {
	db    *gorm.DB
	cache map[int][]byte // 内存缓存密钥
	mutex sync.RWMutex
}

// EncryptionKey 加密密钥数据模型
type EncryptionKey struct {
	Version   int       `gorm:"primaryKey;column:version"`
	KeyData   []byte    `gorm:"column:key_data;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	IsActive  bool      `gorm:"column:is_active;not null;default:true"`
}

// TableName 指定表名
func (EncryptionKey) TableName() string {
	return "encryption_keys"
}

// NewDatabaseKeyManager 创建数据库密钥管理器
func NewDatabaseKeyManager(db *gorm.DB) *DatabaseKeyManager {
	return &DatabaseKeyManager{
		db:    db,
		cache: make(map[int][]byte),
		mutex: sync.RWMutex{},
	}
}

// GetKey 根据版本获取密钥
func (km *DatabaseKeyManager) GetKey(ctx context.Context, version int) ([]byte, error) {
	// 先检查缓存
	km.mutex.RLock()
	if key, exists := km.cache[version]; exists {
		km.mutex.RUnlock()
		// 返回密钥副本
		keyCopy := make([]byte, len(key))
		copy(keyCopy, key)
		return keyCopy, nil
	}
	km.mutex.RUnlock()

	// 从数据库查询
	var encKey EncryptionKey
	err := km.db.WithContext(ctx).
		Where("version = ? AND is_active = ?", version, true).
		First(&encKey).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, domain.NewNotFoundError(fmt.Sprintf("key version %d", version))
		}
		return nil, fmt.Errorf("failed to query key from database: %w", err)
	}

	// 缓存密钥
	km.mutex.Lock()
	km.cache[version] = encKey.KeyData
	km.mutex.Unlock()

	// 返回密钥副本
	keyCopy := make([]byte, len(encKey.KeyData))
	copy(keyCopy, encKey.KeyData)

	return keyCopy, nil
}

// GetCurrentKey 获取当前密钥
func (km *DatabaseKeyManager) GetCurrentKey(ctx context.Context) ([]byte, error) {
	version, err := km.GetCurrentVersion(ctx)
	if err != nil {
		return nil, err
	}

	return km.GetKey(ctx, version)
}

// GetCurrentVersion 获取当前密钥版本
func (km *DatabaseKeyManager) GetCurrentVersion(ctx context.Context) (int, error) {
	var encKey EncryptionKey
	err := km.db.WithContext(ctx).
		Where("is_active = ?", true).
		Order("version DESC").
		First(&encKey).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return 0, domain.NewInvalidStateError("no active key found")
		}
		return 0, fmt.Errorf("failed to query current key version: %w", err)
	}

	return encKey.Version, nil
}

// CreateNewKey 创建新密钥
func (km *DatabaseKeyManager) CreateNewKey(ctx context.Context) (version int, err error) {
	// 生成新的32字节密钥（AES-256）
	keyData := make([]byte, 32)
	if _, err := rand.Read(keyData); err != nil {
		return 0, fmt.Errorf("failed to generate random key: %w", err)
	}

	// 在事务中创建新密钥
	tx := km.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	// 获取下一个版本号
	var maxVersion int
	err = tx.WithContext(ctx).
		Model(&EncryptionKey{}).
		Select("COALESCE(MAX(version), 0)").
		Scan(&maxVersion).Error

	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("failed to get max version: %w", err)
	}

	newVersion := maxVersion + 1

	// 创建新密钥记录
	newKey := EncryptionKey{
		Version:   newVersion,
		KeyData:   keyData,
		CreatedAt: time.Now(),
		IsActive:  true,
	}

	err = tx.WithContext(ctx).Create(&newKey).Error
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("failed to create new key: %w", err)
	}

	// 提交事务
	if err = tx.Commit().Error; err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	// 更新缓存
	km.mutex.Lock()
	km.cache[newVersion] = keyData
	km.mutex.Unlock()

	return newVersion, nil
}

// IsValidVersion 检查版本是否有效
func (km *DatabaseKeyManager) IsValidVersion(ctx context.Context, version int) (bool, error) {
	var count int64
	err := km.db.WithContext(ctx).
		Model(&EncryptionKey{}).
		Where("version = ? AND is_active = ?", version, true).
		Count(&count).Error

	if err != nil {
		return false, fmt.Errorf("failed to check key version: %w", err)
	}

	return count > 0, nil
}

// DeactivateKey 停用指定版本的密钥（软删除）
func (km *DatabaseKeyManager) DeactivateKey(ctx context.Context, version int) error {
	// 检查是否为当前版本
	currentVersion, err := km.GetCurrentVersion(ctx)
	if err != nil {
		return err
	}

	if version == currentVersion {
		return domain.NewBusinessRuleError("cannot deactivate current key version")
	}

	// 更新数据库
	result := km.db.WithContext(ctx).
		Model(&EncryptionKey{}).
		Where("version = ?", version).
		Update("is_active", false)

	if result.Error != nil {
		return fmt.Errorf("failed to deactivate key: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return domain.NewNotFoundError(fmt.Sprintf("key version %d", version))
	}

	// 从缓存中移除
	km.mutex.Lock()
	delete(km.cache, version)
	km.mutex.Unlock()

	return nil
}

// GetAllActiveVersions 获取所有活跃的密钥版本
func (km *DatabaseKeyManager) GetAllActiveVersions(ctx context.Context) ([]int, error) {
	var keys []EncryptionKey
	err := km.db.WithContext(ctx).
		Select("version").
		Where("is_active = ?", true).
		Order("version ASC").
		Find(&keys).Error

	if err != nil {
		return nil, fmt.Errorf("failed to query active key versions: %w", err)
	}

	versions := make([]int, len(keys))
	for i, key := range keys {
		versions[i] = key.Version
	}

	return versions, nil
}

// ClearCache 清空密钥缓存
func (km *DatabaseKeyManager) ClearCache() {
	km.mutex.Lock()
	defer km.mutex.Unlock()

	// 安全清零缓存中的密钥
	for version, key := range km.cache {
		for i := range key {
			key[i] = 0
		}
		delete(km.cache, version)
	}
}
