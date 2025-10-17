package domain

import (
	"time"

	"moeserver/shared/domain"
)

// IdentityVerification 实名认证聚合根
type IdentityVerification struct {
	*domain.BaseAggregateRoot
	userID           string                     // 用户ID
	status           VerificationStatus         // 认证状态
	submittedAt      time.Time                  // 提交时间
	verifiedAt       *time.Time                 // 认证通过时间
	rejectedAt       *time.Time                 // 拒绝时间
	rejectionReason  string                     // 拒绝原因
	verificationData *EncryptedVerificationData // 加密的认证数据
	auditTrail       []VerificationAuditEvent   // 审计轨迹
}

// VerificationAuditEvent 认证审计事件
type VerificationAuditEvent struct {
	Action    string                 // 操作类型
	ActorID   string                 // 操作者ID
	ActorType string                 // 操作者类型 (user, admin, system)
	Details   map[string]interface{} // 操作详情
	IPAddress string                 // IP地址
	UserAgent string                 // 用户代理
	Timestamp time.Time              // 时间戳
}

// NewIdentityVerification 创建新的实名认证
func NewIdentityVerification(userID string, verificationData *EncryptedVerificationData) (*IdentityVerification, error) {
	if userID == "" {
		return nil, domain.NewValidationError("user ID cannot be empty")
	}

	if verificationData == nil {
		return nil, domain.NewValidationError("verification data cannot be nil")
	}

	verification := &IdentityVerification{
		BaseAggregateRoot: domain.NewBaseAggregateRoot(),
		userID:            userID,
		status:            StatusPending,
		submittedAt:       time.Now(),
		verificationData:  verificationData,
		auditTrail:        make([]VerificationAuditEvent, 0),
	}

	// 添加提交审计事件
	verification.addAuditEvent("submitted", userID, "user", map[string]interface{}{
		"status": StatusPending.String(),
	}, "", "")

	// 发布认证提交事件
	verification.AddDomainEvent(NewIdentityVerificationSubmittedEvent(
		verification.ID(),
		userID,
		verification.submittedAt,
	))

	return verification, nil
}

// UserID 获取用户ID
func (iv *IdentityVerification) UserID() string {
	return iv.userID
}

// Status 获取认证状态
func (iv *IdentityVerification) Status() VerificationStatus {
	return iv.status
}

// SubmittedAt 获取提交时间
func (iv *IdentityVerification) SubmittedAt() time.Time {
	return iv.submittedAt
}

// VerifiedAt 获取认证通过时间
func (iv *IdentityVerification) VerifiedAt() *time.Time {
	return iv.verifiedAt
}

// RejectedAt 获取拒绝时间
func (iv *IdentityVerification) RejectedAt() *time.Time {
	return iv.rejectedAt
}

// RejectionReason 获取拒绝原因
func (iv *IdentityVerification) RejectionReason() string {
	return iv.rejectionReason
}

// VerificationData 获取认证数据
func (iv *IdentityVerification) VerificationData() *EncryptedVerificationData {
	return iv.verificationData
}

// AuditTrail 获取审计轨迹
func (iv *IdentityVerification) AuditTrail() []VerificationAuditEvent {
	// 返回副本以防止外部修改
	trail := make([]VerificationAuditEvent, len(iv.auditTrail))
	copy(trail, iv.auditTrail)
	return trail
}

// IsVerified 检查是否已认证
func (iv *IdentityVerification) IsVerified() bool {
	return iv.status == StatusVerified
}

// IsPending 检查是否待审核
func (iv *IdentityVerification) IsPending() bool {
	return iv.status == StatusPending
}

// IsRejected 检查是否已拒绝
func (iv *IdentityVerification) IsRejected() bool {
	return iv.status == StatusRejected
}

// IsExpired 检查是否已过期
func (iv *IdentityVerification) IsExpired() bool {
	return iv.status == StatusExpired
}

// Verify 通过认证
func (iv *IdentityVerification) Verify(verifierID string, ipAddress, userAgent string) error {
	if verifierID == "" {
		return domain.NewValidationError("verifier ID cannot be empty")
	}

	// 验证状态转换
	if err := iv.status.Validate(StatusVerified); err != nil {
		return err
	}

	now := time.Now()
	iv.status = StatusVerified
	iv.verifiedAt = &now
	iv.rejectionReason = "" // 清空拒绝原因

	// 添加审计事件
	iv.addAuditEvent("verified", verifierID, "admin", map[string]interface{}{
		"status":      StatusVerified.String(),
		"verified_at": now,
	}, ipAddress, userAgent)

	// 发布认证通过事件
	iv.AddDomainEvent(NewIdentityVerificationVerifiedEvent(
		iv.ID(),
		iv.userID,
		verifierID,
		now,
	))

	return nil
}

// Reject 拒绝认证
func (iv *IdentityVerification) Reject(verifierID, reason, ipAddress, userAgent string) error {
	if verifierID == "" {
		return domain.NewValidationError("verifier ID cannot be empty")
	}

	if reason == "" {
		return domain.NewValidationError("rejection reason cannot be empty")
	}

	// 验证状态转换
	if err := iv.status.Validate(StatusRejected); err != nil {
		return err
	}

	now := time.Now()
	iv.status = StatusRejected
	iv.rejectedAt = &now
	iv.rejectionReason = reason

	// 添加审计事件
	iv.addAuditEvent("rejected", verifierID, "admin", map[string]interface{}{
		"status":           StatusRejected.String(),
		"rejected_at":      now,
		"rejection_reason": reason,
	}, ipAddress, userAgent)

	// 发布认证拒绝事件
	iv.AddDomainEvent(NewIdentityVerificationRejectedEvent(
		iv.ID(),
		iv.userID,
		verifierID,
		reason,
		now,
	))

	return nil
}

// Expire 设置为过期状态
func (iv *IdentityVerification) Expire() error {
	// 验证状态转换
	if err := iv.status.Validate(StatusExpired); err != nil {
		return err
	}

	iv.status = StatusExpired

	// 添加审计事件
	iv.addAuditEvent("expired", "system", "system", map[string]interface{}{
		"status": StatusExpired.String(),
	}, "", "")

	// 发布认证过期事件
	iv.AddDomainEvent(NewIdentityVerificationExpiredEvent(
		iv.ID(),
		iv.userID,
		time.Now(),
	))

	return nil
}

// Resubmit 重新提交认证（用于被拒绝或过期后的重新提交）
func (iv *IdentityVerification) Resubmit(newVerificationData *EncryptedVerificationData, ipAddress, userAgent string) error {
	if newVerificationData == nil {
		return domain.NewValidationError("new verification data cannot be nil")
	}

	// 只有被拒绝或过期的认证才能重新提交
	if iv.status != StatusRejected && iv.status != StatusExpired {
		return domain.NewBusinessRuleError("only rejected or expired verifications can be resubmitted")
	}

	// 验证状态转换
	if err := iv.status.Validate(StatusPending); err != nil {
		return err
	}

	now := time.Now()
	iv.status = StatusPending
	iv.submittedAt = now
	iv.verifiedAt = nil
	iv.rejectedAt = nil
	iv.rejectionReason = ""
	iv.verificationData = newVerificationData

	// 添加审计事件
	iv.addAuditEvent("resubmitted", iv.userID, "user", map[string]interface{}{
		"status":       StatusPending.String(),
		"submitted_at": now,
	}, ipAddress, userAgent)

	// 发布重新提交事件
	iv.AddDomainEvent(NewIdentityVerificationResubmittedEvent(
		iv.ID(),
		iv.userID,
		now,
	))

	return nil
}

// addAuditEvent 添加审计事件
func (iv *IdentityVerification) addAuditEvent(action, actorID, actorType string, details map[string]interface{}, ipAddress, userAgent string) {
	event := VerificationAuditEvent{
		Action:    action,
		ActorID:   actorID,
		ActorType: actorType,
		Details:   details,
		IPAddress: ipAddress,
		UserAgent: userAgent,
		Timestamp: time.Now(),
	}

	iv.auditTrail = append(iv.auditTrail, event)
}

// ReconstructIdentityVerification 重建实名认证对象（从数据库加载时使用）
func ReconstructIdentityVerification(
	id, userID string,
	status VerificationStatus,
	submittedAt time.Time,
	verifiedAt, rejectedAt *time.Time,
	rejectionReason string,
	verificationData *EncryptedVerificationData,
	auditTrail []VerificationAuditEvent,
) *IdentityVerification {
	baseAggregate := domain.NewBaseAggregateRootWithID(id)

	return &IdentityVerification{
		BaseAggregateRoot: baseAggregate,
		userID:            userID,
		status:            status,
		submittedAt:       submittedAt,
		verifiedAt:        verifiedAt,
		rejectedAt:        rejectedAt,
		rejectionReason:   rejectionReason,
		verificationData:  verificationData,
		auditTrail:        auditTrail,
	}
}
