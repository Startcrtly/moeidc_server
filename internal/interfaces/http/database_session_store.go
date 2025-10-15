package http

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"
)

// DatabaseSessionStore 数据库会话存储实现
type DatabaseSessionStore struct {
	sessionRepo domain.SessionRepository
	userRepo    domain.UserRepository
	logger      logging.Logger
}

// NewDatabaseSessionStore 创建数据库会话存储
func NewDatabaseSessionStore(sessionRepo domain.SessionRepository, userRepo domain.UserRepository, logger logging.Logger) *DatabaseSessionStore {
	return &DatabaseSessionStore{
		sessionRepo: sessionRepo,
		userRepo:    userRepo,
		logger:      logger,
	}
}

// Set 设置会话（数据库会话存储不需要实现此方法，因为会话由认证服务管理）
func (s *DatabaseSessionStore) Set(sessionID string, userInfo *UserInfo, expiration time.Duration) error {
	// 数据库会话存储不需要实现此方法，因为会话由认证服务管理
	return fmt.Errorf("database session store does not support Set operation")
}

// Get 获取会话
func (s *DatabaseSessionStore) Get(sessionID string) (*UserInfo, error) {
	ctx := context.Background()

	// 从数据库获取会话
	session, err := s.sessionRepo.FindBySessionID(sessionID)
	if err != nil {
		s.logger.Debug("Session not found in database",
			logging.NewField("session_id", sessionID),
			logging.NewField("error", err.Error()))
		return nil, fmt.Errorf("session not found")
	}

	// 检查会话是否过期
	if session.IsExpired() {
		s.logger.Debug("Session expired",
			logging.NewField("session_id", sessionID),
			logging.NewField("expires_at", session.ExpiresAt()))
		return nil, fmt.Errorf("session expired")
	}

	// 获取用户信息
	user, err := s.userRepo.FindByID(ctx, session.UserID())
	if err != nil {
		s.logger.Debug("User not found for session",
			logging.NewField("session_id", sessionID),
			logging.NewField("user_id", session.UserID()),
			logging.NewField("error", err.Error()))
		return nil, fmt.Errorf("user not found")
	}

	// 转换为UserInfo
	userInfo := &UserInfo{
		ID:       user.ID(),
		Username: user.Username(),
		Email:    user.Email().Value(),
		Roles:    user.Roles(),
		IsActive: user.IsActive(),
	}

	return userInfo, nil
}

// Delete 删除会话
func (s *DatabaseSessionStore) Delete(sessionID string) error {
	ctx := context.Background()

	// 从数据库获取会话
	session, err := s.sessionRepo.FindBySessionID(sessionID)
	if err != nil {
		return fmt.Errorf("session not found: %w", err)
	}

	// 删除会话
	return s.sessionRepo.Delete(ctx, session.ID())
}

// Refresh 刷新会话过期时间
func (s *DatabaseSessionStore) Refresh(sessionID string, expiration time.Duration) error {
	ctx := context.Background()

	// 从数据库获取会话
	session, err := s.sessionRepo.FindBySessionID(sessionID)
	if err != nil {
		return fmt.Errorf("session not found: %w", err)
	}

	// 更新过期时间
	newExpiresAt := time.Now().Add(expiration)
	err = session.ExtendExpiration(newExpiresAt)
	if err != nil {
		return fmt.Errorf("failed to extend session expiration: %w", err)
	}

	// 保存更新后的会话
	return s.sessionRepo.Save(ctx, session)
}