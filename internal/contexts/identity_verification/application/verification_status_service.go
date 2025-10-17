package application

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"
)

// VerificationStatusService 认证状态查询服务
type VerificationStatusService struct {
	repo        domain.IdentityVerificationRepository
	statusCache VerificationStatusCache
	eventBus    events.EventBus
	logger      logging.Logger
}

// NewVerificationStatusService 创建认证状态查询服务
func NewVerificationStatusService(
	repo domain.IdentityVerificationRepository,
	statusCache VerificationStatusCache,
	eventBus events.EventBus,
	logger logging.Logger,
) *VerificationStatusService {
	return &VerificationStatusService{
		repo:        repo,
		statusCache: statusCache,
		eventBus:    eventBus,
		logger:      logger,
	}
}

// IsUserVerified 快速检查用户是否已认证（优化版本）
func (s *VerificationStatusService) IsUserVerified(ctx context.Context, userID string) (bool, error) {
	if userID == "" {
		return false, NewValidationError("user ID cannot be empty", "")
	}

	// 1. 尝试从多级缓存获取
	if isVerified, found, err := s.statusCache.GetVerificationStatus(ctx, userID); err == nil && found {
		s.logger.Debug("Verification status found in cache",
			logging.NewField("user_id", userID),
			logging.NewField("is_verified", isVerified))
		return isVerified, nil
	}

	s.logger.Debug("Verification status not in cache, querying database",
		logging.NewField("user_id", userID))

	// 2. 从数据库查询
	isVerified, err := s.repo.IsUserVerified(ctx, userID)
	if err != nil {
		s.logger.Error("Failed to check user verification status from database",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
		return false, NewInfrastructureError("failed to check verification status", err)
	}

	// 3. 异步更新缓存（不阻塞主流程）
	go func() {
		cacheCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := s.statusCache.SetVerificationStatus(cacheCtx, userID, isVerified, 15*time.Minute); err != nil {
			s.logger.Warn("Failed to update verification status cache",
				logging.NewField("error", err),
				logging.NewField("user_id", userID))
		} else {
			s.logger.Debug("Updated verification status cache",
				logging.NewField("user_id", userID),
				logging.NewField("is_verified", isVerified))
		}
	}()

	return isVerified, nil
}

// GetCacheStats 获取缓存统计信息
func (s *VerificationStatusService) GetCacheStats() CacheStats {
	return s.statusCache.GetCacheStats()
}

// HandleVerificationStatusChanged 处理认证状态变更事件
func (s *VerificationStatusService) HandleVerificationStatusChanged(ctx context.Context, userID string, newStatus domain.VerificationStatus) error {
	s.logger.Info("Handling verification status change",
		logging.NewField("user_id", userID),
		logging.NewField("new_status", newStatus.String()))

	// 1. 更新缓存
	isVerified := newStatus == domain.StatusVerified
	if err := s.statusCache.SetVerificationStatus(ctx, userID, isVerified, 15*time.Minute); err != nil {
		s.logger.Error("Failed to update verification status cache after status change",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
		return err
	}

	// 2. 发布状态变更事件
	event := NewVerificationStatusChangedEvent(userID, newStatus.String(), isVerified)

	if err := s.eventBus.Publish(ctx, event); err != nil {
		s.logger.Error("Failed to publish verification status changed event",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
		return err
	}

	s.logger.Info("Verification status change handled successfully",
		logging.NewField("user_id", userID),
		logging.NewField("is_verified", isVerified))

	return nil
}

// VerificationStatusChangedEvent 认证状态变更事件
type VerificationStatusChangedEvent struct {
	eventID      string
	aggregateID  string
	userID       string
	status       string
	isVerified   bool
	timestamp    time.Time
	eventVersion int
}

// NewVerificationStatusChangedEvent 创建认证状态变更事件
func NewVerificationStatusChangedEvent(userID, status string, isVerified bool) *VerificationStatusChangedEvent {
	return &VerificationStatusChangedEvent{
		eventID:      fmt.Sprintf("status_changed_%d", time.Now().UnixNano()),
		aggregateID:  userID,
		userID:       userID,
		status:       status,
		isVerified:   isVerified,
		timestamp:    time.Now(),
		eventVersion: 1,
	}
}

// EventID 获取事件ID
func (e *VerificationStatusChangedEvent) EventID() string {
	return e.eventID
}

// EventType 获取事件类型
func (e *VerificationStatusChangedEvent) EventType() string {
	return "VerificationStatusChanged"
}

// AggregateID 获取聚合ID
func (e *VerificationStatusChangedEvent) AggregateID() string {
	return e.aggregateID
}

// AggregateType 获取聚合类型
func (e *VerificationStatusChangedEvent) AggregateType() string {
	return "IdentityVerification"
}

// OccurredOn 获取发生时间
func (e *VerificationStatusChangedEvent) OccurredOn() time.Time {
	return e.timestamp
}

// EventVersion 获取事件版本
func (e *VerificationStatusChangedEvent) EventVersion() int {
	return e.eventVersion
}

// EventData 获取事件数据
func (e *VerificationStatusChangedEvent) EventData() map[string]any {
	return map[string]any{
		"user_id":     e.userID,
		"status":      e.status,
		"is_verified": e.isVerified,
		"timestamp":   e.timestamp,
	}
}

// Serialize 序列化事件
func (e *VerificationStatusChangedEvent) Serialize() ([]byte, error) {
	return json.Marshal(e.EventData())
}

// BatchIsUserVerified 批量检查用户认证状态
func (s *VerificationStatusService) BatchIsUserVerified(ctx context.Context, userIDs []string) (map[string]bool, error) {
	if len(userIDs) == 0 {
		return make(map[string]bool), nil
	}

	if len(userIDs) > 100 {
		return nil, NewValidationError("too many user IDs", "maximum 100 user IDs allowed")
	}

	result := make(map[string]bool, len(userIDs))
	uncachedUserIDs := make([]string, 0)

	// 1. 尝试从缓存批量获取
	for _, userID := range userIDs {
		if isVerified, found, err := s.statusCache.GetVerificationStatus(ctx, userID); err == nil && found {
			result[userID] = isVerified
		} else {
			uncachedUserIDs = append(uncachedUserIDs, userID)
		}
	}

	s.logger.Debug("Batch verification status check",
		logging.NewField("total", len(userIDs)),
		logging.NewField("cached", len(result)),
		logging.NewField("uncached", len(uncachedUserIDs)))

	// 2. 对未缓存的用户ID进行数据库查询
	if len(uncachedUserIDs) > 0 {
		for _, userID := range uncachedUserIDs {
			isVerified, err := s.repo.IsUserVerified(ctx, userID)
			if err != nil {
				s.logger.Error("Failed to check user verification status",
					logging.NewField("error", err),
					logging.NewField("user_id", userID))
				// 继续处理其他用户，不中断整个批量操作
				result[userID] = false
				continue
			}

			result[userID] = isVerified

			// 异步更新缓存
			go func(uid string, verified bool) {
				cacheCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()

				if err := s.statusCache.SetVerificationStatus(cacheCtx, uid, verified, 15*time.Minute); err != nil {
					s.logger.Warn("Failed to update verification status cache",
						logging.NewField("error", err),
						logging.NewField("user_id", uid))
				}
			}(userID, isVerified)
		}
	}

	return result, nil
}

// GetVerificationStatusWithDetails 获取用户认证状态详情（包含缓存优化）
func (s *VerificationStatusService) GetVerificationStatusWithDetails(ctx context.Context, userID string) (*VerificationStatusResponse, error) {
	if userID == "" {
		return nil, NewValidationError("user ID cannot be empty", "")
	}

	// 先检查基本状态（利用缓存）
	isVerified, err := s.IsUserVerified(ctx, userID)
	if err != nil {
		return nil, err
	}

	// 如果用户未认证且缓存中有状态，可以返回简化响应
	if !isVerified {
		// 检查是否有提交记录
		verification, err := s.repo.FindByUserID(ctx, userID)
		if err != nil {
			s.logger.Error("Failed to find verification details",
				logging.NewField("error", err),
				logging.NewField("user_id", userID))
			return nil, NewInfrastructureError("failed to find verification details", err)
		}

		if verification == nil {
			return &VerificationStatusResponse{
				UserID:     userID,
				Status:     "not_submitted",
				IsVerified: false,
			}, nil
		}

		// 返回详细状态
		return s.buildStatusResponse(verification), nil
	}

	// 对于已认证用户，获取完整详情
	verification, err := s.repo.FindByUserID(ctx, userID)
	if err != nil {
		s.logger.Error("Failed to find verification details",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
		return nil, NewInfrastructureError("failed to find verification details", err)
	}

	if verification == nil {
		// 缓存和数据库不一致，清理缓存
		_ = s.statusCache.InvalidateVerificationStatus(ctx, userID)
		return &VerificationStatusResponse{
			UserID:     userID,
			Status:     "not_submitted",
			IsVerified: false,
		}, nil
	}

	return s.buildStatusResponse(verification), nil
}

// RefreshVerificationStatusCache 刷新用户认证状态缓存
func (s *VerificationStatusService) RefreshVerificationStatusCache(ctx context.Context, userID string) error {
	if userID == "" {
		return NewValidationError("user ID cannot be empty", "")
	}

	// 1. 先清理现有缓存
	if err := s.statusCache.InvalidateVerificationStatus(ctx, userID); err != nil {
		s.logger.Warn("Failed to invalidate verification status cache",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
	}

	// 2. 从数据库获取最新状态
	isVerified, err := s.repo.IsUserVerified(ctx, userID)
	if err != nil {
		s.logger.Error("Failed to get verification status from database",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
		return NewInfrastructureError("failed to refresh verification status", err)
	}

	// 3. 更新缓存
	if err := s.statusCache.SetVerificationStatus(ctx, userID, isVerified, 15*time.Minute); err != nil {
		s.logger.Error("Failed to update verification status cache",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
		return NewInfrastructureError("failed to update verification status cache", err)
	}

	s.logger.Info("Refreshed verification status cache",
		logging.NewField("user_id", userID),
		logging.NewField("is_verified", isVerified))

	return nil
}

// BatchRefreshVerificationStatusCache 批量刷新认证状态缓存
func (s *VerificationStatusService) BatchRefreshVerificationStatusCache(ctx context.Context, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}

	if len(userIDs) > 100 {
		return NewValidationError("too many user IDs", "maximum 100 user IDs allowed")
	}

	// 1. 批量清理缓存
	if err := s.statusCache.BatchInvalidateVerificationStatus(ctx, userIDs); err != nil {
		s.logger.Warn("Failed to batch invalidate verification status cache",
			logging.NewField("error", err))
	}

	// 2. 逐个刷新（可以考虑并发优化）
	successCount := 0
	for _, userID := range userIDs {
		if err := s.RefreshVerificationStatusCache(ctx, userID); err != nil {
			s.logger.Error("Failed to refresh verification status cache",
				logging.NewField("error", err),
				logging.NewField("user_id", userID))
		} else {
			successCount++
		}
	}

	s.logger.Info("Batch refresh verification status cache completed",
		logging.NewField("total", len(userIDs)),
		logging.NewField("success", successCount))

	return nil
}

// buildStatusResponse 构建状态响应
func (s *VerificationStatusService) buildStatusResponse(verification *domain.IdentityVerification) *VerificationStatusResponse {
	submittedAt := verification.SubmittedAt()
	response := &VerificationStatusResponse{
		UserID:          verification.UserID(),
		Status:          verification.Status().String(),
		IsVerified:      verification.IsVerified(),
		SubmittedAt:     &submittedAt,
		RejectionReason: verification.RejectionReason(),
	}

	if verification.VerifiedAt() != nil {
		response.VerifiedAt = verification.VerifiedAt()
	}

	if verification.RejectedAt() != nil {
		response.RejectedAt = verification.RejectedAt()
	}

	return response
}
