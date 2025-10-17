package domain

import (
	"fmt"
	"moeserver/shared/domain"
)

// VerificationStatus 实名认证状态枚举
type VerificationStatus int

const (
	// StatusPending 待审核状态
	StatusPending VerificationStatus = iota
	// StatusVerified 已认证状态
	StatusVerified
	// StatusRejected 已拒绝状态
	StatusRejected
	// StatusExpired 已过期状态
	StatusExpired
)

// String 返回状态的字符串表示
func (s VerificationStatus) String() string {
	switch s {
	case StatusPending:
		return "pending"
	case StatusVerified:
		return "verified"
	case StatusRejected:
		return "rejected"
	case StatusExpired:
		return "expired"
	default:
		return "unknown"
	}
}

// IsValid 检查状态是否有效
func (s VerificationStatus) IsValid() bool {
	return s >= StatusPending && s <= StatusExpired
}

// CanTransitionTo 检查是否可以转换到目标状态
func (s VerificationStatus) CanTransitionTo(target VerificationStatus) bool {
	switch s {
	case StatusPending:
		return target == StatusVerified || target == StatusRejected || target == StatusExpired
	case StatusVerified:
		return target == StatusExpired
	case StatusRejected:
		return target == StatusPending // 允许重新提交
	case StatusExpired:
		return target == StatusPending // 允许重新提交
	default:
		return false
	}
}

// Validate 验证状态转换
func (s VerificationStatus) Validate(target VerificationStatus) error {
	if !s.IsValid() {
		return domain.NewValidationError(fmt.Sprintf("invalid current status: %v", s))
	}

	if !target.IsValid() {
		return domain.NewValidationError(fmt.Sprintf("invalid target status: %v", target))
	}

	if !s.CanTransitionTo(target) {
		return domain.NewBusinessRuleError(fmt.Sprintf("cannot transition from %s to %s", s.String(), target.String()))
	}

	return nil
}

// IsFinal 检查是否为最终状态
func (s VerificationStatus) IsFinal() bool {
	return s == StatusVerified || s == StatusExpired
}

// IsActive 检查是否为活跃状态（可以进行操作）
func (s VerificationStatus) IsActive() bool {
	return s == StatusPending || s == StatusVerified
}
