package application

import (
	"context"

	"moeserver/internal/contexts/identity_verification/domain"
	shareddomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"
)

// VerificationEventHandler 认证事件处理器
type VerificationEventHandler struct {
	statusService *VerificationStatusService
	logger        logging.Logger
}

// NewVerificationEventHandler 创建认证事件处理器
func NewVerificationEventHandler(
	statusService *VerificationStatusService,
	logger logging.Logger,
) *VerificationEventHandler {
	return &VerificationEventHandler{
		statusService: statusService,
		logger:        logger,
	}
}

// HandleIdentityVerificationSubmitted 处理认证提交事件
func (h *VerificationEventHandler) HandleIdentityVerificationSubmitted(ctx context.Context, event *domain.IdentityVerificationSubmittedEvent) error {
	h.logger.Info("Handling identity verification submitted event",
		logging.NewField("user_id", event.UserID()),
		logging.NewField("verification_id", event.AggregateID()))

	// 更新缓存状态为未认证（因为刚提交，还在待审核状态）
	if err := h.statusService.HandleVerificationStatusChanged(ctx, event.UserID(), domain.StatusPending); err != nil {
		h.logger.Error("Failed to handle verification status change for submitted event",
			logging.NewField("error", err),
			logging.NewField("user_id", event.UserID()))
		return err
	}

	return nil
}

// HandleIdentityVerificationVerified 处理认证通过事件
func (h *VerificationEventHandler) HandleIdentityVerificationVerified(ctx context.Context, event *domain.IdentityVerificationVerifiedEvent) error {
	h.logger.Info("Handling identity verification verified event",
		logging.NewField("user_id", event.UserID()),
		logging.NewField("verification_id", event.AggregateID()),
		logging.NewField("verifier_id", event.VerifierID()))

	// 更新缓存状态为已认证
	if err := h.statusService.HandleVerificationStatusChanged(ctx, event.UserID(), domain.StatusVerified); err != nil {
		h.logger.Error("Failed to handle verification status change for verified event",
			logging.NewField("error", err),
			logging.NewField("user_id", event.UserID()))
		return err
	}

	return nil
}

// HandleIdentityVerificationRejected 处理认证拒绝事件
func (h *VerificationEventHandler) HandleIdentityVerificationRejected(ctx context.Context, event *domain.IdentityVerificationRejectedEvent) error {
	h.logger.Info("Handling identity verification rejected event",
		logging.NewField("user_id", event.UserID()),
		logging.NewField("verification_id", event.AggregateID()),
		logging.NewField("verifier_id", event.VerifierID()),
		logging.NewField("reason", event.Reason()))

	// 更新缓存状态为拒绝（仍然是未认证状态）
	if err := h.statusService.HandleVerificationStatusChanged(ctx, event.UserID(), domain.StatusRejected); err != nil {
		h.logger.Error("Failed to handle verification status change for rejected event",
			logging.NewField("error", err),
			logging.NewField("user_id", event.UserID()))
		return err
	}

	return nil
}

// HandleIdentityVerificationExpired 处理认证过期事件
func (h *VerificationEventHandler) HandleIdentityVerificationExpired(ctx context.Context, event *domain.IdentityVerificationExpiredEvent) error {
	h.logger.Info("Handling identity verification expired event",
		logging.NewField("user_id", event.UserID()),
		logging.NewField("verification_id", event.AggregateID()))

	// 更新缓存状态为过期（仍然是未认证状态）
	if err := h.statusService.HandleVerificationStatusChanged(ctx, event.UserID(), domain.StatusExpired); err != nil {
		h.logger.Error("Failed to handle verification status change for expired event",
			logging.NewField("error", err),
			logging.NewField("user_id", event.UserID()))
		return err
	}

	return nil
}

// HandleIdentityVerificationResubmitted 处理认证重新提交事件
func (h *VerificationEventHandler) HandleIdentityVerificationResubmitted(ctx context.Context, event *domain.IdentityVerificationResubmittedEvent) error {
	h.logger.Info("Handling identity verification resubmitted event",
		logging.NewField("user_id", event.UserID()),
		logging.NewField("verification_id", event.AggregateID()))

	// 更新缓存状态为待审核
	if err := h.statusService.HandleVerificationStatusChanged(ctx, event.UserID(), domain.StatusPending); err != nil {
		h.logger.Error("Failed to handle verification status change for resubmitted event",
			logging.NewField("error", err),
			logging.NewField("user_id", event.UserID()))
		return err
	}

	return nil
}

// Handle 实现EventHandler接口
func (h *VerificationEventHandler) Handle(ctx context.Context, event shareddomain.Event) error {
	switch e := event.(type) {
	case *domain.IdentityVerificationSubmittedEvent:
		return h.HandleIdentityVerificationSubmitted(ctx, e)
	case *domain.IdentityVerificationVerifiedEvent:
		return h.HandleIdentityVerificationVerified(ctx, e)
	case *domain.IdentityVerificationRejectedEvent:
		return h.HandleIdentityVerificationRejected(ctx, e)
	case *domain.IdentityVerificationExpiredEvent:
		return h.HandleIdentityVerificationExpired(ctx, e)
	case *domain.IdentityVerificationResubmittedEvent:
		return h.HandleIdentityVerificationResubmitted(ctx, e)
	default:
		return nil
	}
}

// CanHandle 检查是否可以处理该事件
func (h *VerificationEventHandler) CanHandle(event shareddomain.Event) bool {
	switch event.(type) {
	case *domain.IdentityVerificationSubmittedEvent,
		*domain.IdentityVerificationVerifiedEvent,
		*domain.IdentityVerificationRejectedEvent,
		*domain.IdentityVerificationExpiredEvent,
		*domain.IdentityVerificationResubmittedEvent:
		return true
	default:
		return false
	}
}

// RegisterEventHandlers 注册事件处理器
func (h *VerificationEventHandler) RegisterEventHandlers(eventBus events.EventBus) error {
	// 注册认证提交事件处理器
	if err := eventBus.Subscribe("IdentityVerificationSubmitted", h); err != nil {
		return err
	}

	// 注册认证通过事件处理器
	if err := eventBus.Subscribe("IdentityVerificationVerified", h); err != nil {
		return err
	}

	// 注册认证拒绝事件处理器
	if err := eventBus.Subscribe("IdentityVerificationRejected", h); err != nil {
		return err
	}

	// 注册认证过期事件处理器
	if err := eventBus.Subscribe("IdentityVerificationExpired", h); err != nil {
		return err
	}

	// 注册认证重新提交事件处理器
	if err := eventBus.Subscribe("IdentityVerificationResubmitted", h); err != nil {
		return err
	}

	h.logger.Info("Verification event handlers registered successfully")

	return nil
}
