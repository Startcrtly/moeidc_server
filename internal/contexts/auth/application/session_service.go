package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/auth/domain"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/persistence"
)

// SessionService 会话服务
type SessionService struct {
	sessionRepo domain.SessionRepository
	uow         persistence.UnitOfWork
	eventBus    events.EventBus
}

// NewSessionService 创建会话服务
func NewSessionService(
	sessionRepo domain.SessionRepository,
	uow persistence.UnitOfWork,
	eventBus events.EventBus,
) *SessionService {
	return &SessionService{
		sessionRepo: sessionRepo,
		uow:         uow,
		eventBus:    eventBus,
	}
}

// GetSession 获取会话
func (s *SessionService) GetSession(ctx context.Context, sessionID string) (*SessionDTO, error) {
	session, err := s.sessionRepo.FindBySessionID(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("查找会话失败: %w", err)
	}

	return &SessionDTO{
		SessionID: session.SessionID(),
		ClientInfo: ClientInfo{
			IPAddress: session.ClientInfo().IPAddress,
			UserAgent: session.ClientInfo().UserAgent,
			DeviceID:  session.ClientInfo().DeviceID,
		},
		ExpiresAt: session.ExpiresAt(),
		IsActive:  session.IsActive(),
		CreatedAt: session.CreatedAt(),
	}, nil
}

// GetUserSessions 获取用户的所有会话
func (s *SessionService) GetUserSessions(ctx context.Context, userID string) ([]*SessionDTO, error) {
	sessions, err := s.sessionRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("查找用户会话失败: %w", err)
	}

	sessionDTOs := make([]*SessionDTO, len(sessions))
	for i, session := range sessions {
		sessionDTOs[i] = &SessionDTO{
			SessionID: session.SessionID(),
			ClientInfo: ClientInfo{
				IPAddress: session.ClientInfo().IPAddress,
				UserAgent: session.ClientInfo().UserAgent,
				DeviceID:  session.ClientInfo().DeviceID,
			},
			ExpiresAt: session.ExpiresAt(),
			IsActive:  session.IsActive(),
			CreatedAt: session.CreatedAt(),
		}
	}

	return sessionDTOs, nil
}

// GetActiveSessions 获取用户的活跃会话
func (s *SessionService) GetActiveSessions(ctx context.Context, userID string) ([]*SessionDTO, error) {
	sessions, err := s.sessionRepo.FindActiveByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("查找用户活跃会话失败: %w", err)
	}

	sessionDTOs := make([]*SessionDTO, len(sessions))
	for i, session := range sessions {
		sessionDTOs[i] = &SessionDTO{
			SessionID: session.SessionID(),
			ClientInfo: ClientInfo{
				IPAddress: session.ClientInfo().IPAddress,
				UserAgent: session.ClientInfo().UserAgent,
				DeviceID:  session.ClientInfo().DeviceID,
			},
			ExpiresAt: session.ExpiresAt(),
			IsActive:  session.IsActive(),
			CreatedAt: session.CreatedAt(),
		}
	}

	return sessionDTOs, nil
}

// InvalidateSession 使会话失效
func (s *SessionService) InvalidateSession(ctx context.Context, sessionID string) error {
	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			err := s.uow.Rollback(ctx)
			if err != nil {
				return
			}
			panic(r)
		}
	}()

	// 查找会话
	session, err := s.sessionRepo.FindBySessionID(ctx, sessionID)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("查找会话失败: %w", err)
	}

	// 使会话失效
	if err := session.Invalidate(); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("使会话失效失败: %w", err)
	}

	// 保存会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("保存会话失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return fmt.Errorf("提交工作单元失败: %w", err)
	}

	return nil
}

// InvalidateUserSessions 使用户的所有会话失效
func (s *SessionService) InvalidateUserSessions(ctx context.Context, userID string) error {
	return s.sessionRepo.InvalidateSessionsByUserID(ctx, userID)
}

// ExtendSession 延长会话过期时间
func (s *SessionService) ExtendSession(ctx context.Context, sessionID string, newExpiresAt time.Time) error {
	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			err := s.uow.Rollback(ctx)
			if err != nil {
				return
			}
			panic(r)
		}
	}()

	// 查找会话
	session, err := s.sessionRepo.FindBySessionID(ctx, sessionID)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("查找会话失败: %w", err)
	}

	// 延长会话
	if err := session.ExtendExpiration(newExpiresAt); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("延长会话失败: %w", err)
	}

	// 保存会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("保存会话失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return fmt.Errorf("提交工作单元失败: %w", err)
	}

	return nil
}

// CleanupExpiredSessions 清理过期会话
func (s *SessionService) CleanupExpiredSessions(ctx context.Context) error {
	return s.sessionRepo.DeleteExpiredSessions(ctx)
}

// GetSessionStats 获取会话统计信息
func (s *SessionService) GetSessionStats(ctx context.Context) (*SessionStats, error) {
	totalSessions, err := s.sessionRepo.CountActiveSessions(ctx)
	if err != nil {
		return nil, fmt.Errorf("统计活跃会话失败: %w", err)
	}

	return &SessionStats{
		ActiveSessions: totalSessions,
	}, nil
}

// GetUserSessionStats 获取用户会话统计信息
func (s *SessionService) GetUserSessionStats(ctx context.Context, userID string) (*UserSessionStats, error) {
	activeSessions, err := s.sessionRepo.CountActiveSessionsByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("统计用户活跃会话失败: %w", err)
	}

	return &UserSessionStats{
		UserID:         userID,
		ActiveSessions: activeSessions,
	}, nil
}

// SessionStats 会话统计信息
type SessionStats struct {
	ActiveSessions int64 `json:"active_sessions"`
}

// UserSessionStats 用户会话统计信息
type UserSessionStats struct {
	UserID         string `json:"user_id"`
	ActiveSessions int64  `json:"active_sessions"`
}
