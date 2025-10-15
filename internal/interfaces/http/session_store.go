package http

import (
	"fmt"
	"sync"
	"time"
)

// SessionData 会话数据
type SessionData struct {
	UserInfo  *UserInfo
	ExpiresAt time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IsExpired 检查会话是否过期
func (s *SessionData) IsExpired() bool {
	return time.Now().After(s.ExpiresAt)
}

// MemorySessionStore 内存会话存储
type MemorySessionStore struct {
	sessions map[string]*SessionData
	mutex    sync.RWMutex

	// 清理过期会话的定时器
	cleanupTicker *time.Ticker
	stopCleanup   chan bool
}

// NewMemorySessionStore 创建内存会话存储
func NewMemorySessionStore() *MemorySessionStore {
	store := &MemorySessionStore{
		sessions:    make(map[string]*SessionData),
		stopCleanup: make(chan bool),
	}

	// 启动清理过期会话的协程
	store.startCleanup()

	return store
}

// Set 设置会话
func (s *MemorySessionStore) Set(sessionID string, userInfo *UserInfo, expiration time.Duration) error {
	if sessionID == "" {
		return fmt.Errorf("session ID cannot be empty")
	}

	if userInfo == nil {
		return fmt.Errorf("user info cannot be nil")
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	now := time.Now()
	s.sessions[sessionID] = &SessionData{
		UserInfo:  userInfo,
		ExpiresAt: now.Add(expiration),
		CreatedAt: now,
		UpdatedAt: now,
	}

	return nil
}

// Get 获取会话
func (s *MemorySessionStore) Get(sessionID string) (*UserInfo, error) {
	if sessionID == "" {
		return nil, fmt.Errorf("session ID cannot be empty")
	}

	s.mutex.RLock()
	defer s.mutex.RUnlock()

	sessionData, exists := s.sessions[sessionID]
	if !exists {
		return nil, fmt.Errorf("session not found")
	}

	if sessionData.IsExpired() {
		// 异步删除过期会话
		go func() {
			s.mutex.Lock()
			delete(s.sessions, sessionID)
			s.mutex.Unlock()
		}()
		return nil, fmt.Errorf("session expired")
	}

	return sessionData.UserInfo, nil
}

// Delete 删除会话
func (s *MemorySessionStore) Delete(sessionID string) error {
	if sessionID == "" {
		return fmt.Errorf("session ID cannot be empty")
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	delete(s.sessions, sessionID)
	return nil
}

// Refresh 刷新会话过期时间
func (s *MemorySessionStore) Refresh(sessionID string, expiration time.Duration) error {
	if sessionID == "" {
		return fmt.Errorf("session ID cannot be empty")
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	sessionData, exists := s.sessions[sessionID]
	if !exists {
		return fmt.Errorf("session not found")
	}

	if sessionData.IsExpired() {
		delete(s.sessions, sessionID)
		return fmt.Errorf("session expired")
	}

	now := time.Now()
	sessionData.ExpiresAt = now.Add(expiration)
	sessionData.UpdatedAt = now

	return nil
}

// Count 获取当前会话数量
func (s *MemorySessionStore) Count() int {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	return len(s.sessions)
}

// GetActiveSessions 获取活跃会话数量
func (s *MemorySessionStore) GetActiveSessions() int {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	count := 0
	now := time.Now()

	for _, sessionData := range s.sessions {
		if now.Before(sessionData.ExpiresAt) {
			count++
		}
	}

	return count
}

// Clear 清空所有会话
func (s *MemorySessionStore) Clear() {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.sessions = make(map[string]*SessionData)
}

// Close 关闭会话存储
func (s *MemorySessionStore) Close() {
	if s.cleanupTicker != nil {
		s.cleanupTicker.Stop()
	}

	select {
	case s.stopCleanup <- true:
	default:
	}

	s.Clear()
}

// startCleanup 启动清理过期会话的协程
func (s *MemorySessionStore) startCleanup() {
	s.cleanupTicker = time.NewTicker(5 * time.Minute) // 每5分钟清理一次

	go func() {
		for {
			select {
			case <-s.cleanupTicker.C:
				s.cleanupExpiredSessions()
			case <-s.stopCleanup:
				return
			}
		}
	}()
}

// cleanupExpiredSessions 清理过期会话
func (s *MemorySessionStore) cleanupExpiredSessions() {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	now := time.Now()
	expiredSessions := make([]string, 0)

	// 找出过期的会话
	for sessionID, sessionData := range s.sessions {
		if now.After(sessionData.ExpiresAt) {
			expiredSessions = append(expiredSessions, sessionID)
		}
	}

	// 删除过期的会话
	for _, sessionID := range expiredSessions {
		delete(s.sessions, sessionID)
	}

	if len(expiredSessions) > 0 {
		// 这里可以添加日志记录
		// fmt.Printf("Cleaned up %d expired sessions\n", len(expiredSessions))
	}
}
