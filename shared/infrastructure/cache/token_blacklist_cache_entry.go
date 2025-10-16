package cache

import (
	"encoding/json"
	"time"
)

// L1CacheEntry L1缓存条目
type L1CacheEntry struct {
	IsBlacklisted bool      `json:"is_blacklisted"`
	ExpiresAt     time.Time `json:"expires_at"`
	CachedAt      time.Time `json:"cached_at"`
	AccessCount   int64     `json:"access_count"`
	LastAccessed  time.Time `json:"last_accessed"`
}

// NewL1CacheEntry 创建L1缓存条目
func NewL1CacheEntry(isBlacklisted bool, expiresAt time.Time) *L1CacheEntry {
	now := time.Now()
	return &L1CacheEntry{
		IsBlacklisted: isBlacklisted,
		ExpiresAt:     expiresAt,
		CachedAt:      now,
		AccessCount:   0,
		LastAccessed:  now,
	}
}

// IsExpired 检查L1缓存条目是否过期
func (e *L1CacheEntry) IsExpired() bool {
	return time.Now().After(e.ExpiresAt)
}

// Touch 更新访问信息
func (e *L1CacheEntry) Touch() {
	e.AccessCount++
	e.LastAccessed = time.Now()
}

// Age 获取缓存条目年龄
func (e *L1CacheEntry) Age() time.Duration {
	return time.Since(e.CachedAt)
}

// L2CacheEntry L2缓存条目 (JSON格式存储在DragonflyDB)
type L2CacheEntry struct {
	TokenHash     string    `json:"token_hash"`
	IsBlacklisted bool      `json:"is_blacklisted"`
	ExpiresAt     time.Time `json:"expires_at"`
	Reason        string    `json:"reason,omitempty"`
	CachedAt      time.Time `json:"cached_at"`
	Version       int       `json:"version"`
}

// NewL2CacheEntry 创建L2缓存条目
func NewL2CacheEntry(tokenHash string, isBlacklisted bool, expiresAt time.Time, reason string) *L2CacheEntry {
	return &L2CacheEntry{
		TokenHash:     tokenHash,
		IsBlacklisted: isBlacklisted,
		ExpiresAt:     expiresAt,
		Reason:        reason,
		CachedAt:      time.Now(),
		Version:       1,
	}
}

// IsExpired 检查L2缓存条目是否过期
func (e *L2CacheEntry) IsExpired() bool {
	return time.Now().After(e.ExpiresAt)
}

// ToJSON 序列化为JSON
func (e *L2CacheEntry) ToJSON() ([]byte, error) {
	return json.Marshal(e)
}

// FromJSON 从JSON反序列化
func (e *L2CacheEntry) FromJSON(data []byte) error {
	return json.Unmarshal(data, e)
}

// Age 获取缓存条目年龄
func (e *L2CacheEntry) Age() time.Duration {
	return time.Since(e.CachedAt)
}

// CacheKey 生成缓存键
func (e *L2CacheEntry) CacheKey(prefix string) string {
	return prefix + e.TokenHash
}

// BatchCacheEntry 批量缓存条目
type BatchCacheEntry struct {
	Entries []L2CacheEntry `json:"entries"`
	Count   int            `json:"count"`
	BatchID string         `json:"batch_id"`
}

// NewBatchCacheEntry 创建批量缓存条目
func NewBatchCacheEntry(entries []L2CacheEntry, batchID string) *BatchCacheEntry {
	return &BatchCacheEntry{
		Entries: entries,
		Count:   len(entries),
		BatchID: batchID,
	}
}

// ToJSON 序列化为JSON
func (b *BatchCacheEntry) ToJSON() ([]byte, error) {
	return json.Marshal(b)
}

// FromJSON 从JSON反序列化
func (b *BatchCacheEntry) FromJSON(data []byte) error {
	return json.Unmarshal(data, b)
}
