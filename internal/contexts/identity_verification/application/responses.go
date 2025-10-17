package application

import (
	"time"
)

// SubmitVerificationResponse 提交认证响应
type SubmitVerificationResponse struct {
	VerificationID string    `json:"verification_id"`
	Status         string    `json:"status"`
	SubmittedAt    time.Time `json:"submitted_at"`
	Message        string    `json:"message"`
}

// VerificationStatusResponse 认证状态响应
type VerificationStatusResponse struct {
	UserID          string     `json:"user_id"`
	Status          string     `json:"status"`
	IsVerified      bool       `json:"is_verified"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	VerifiedAt      *time.Time `json:"verified_at,omitempty"`
	RejectedAt      *time.Time `json:"rejected_at,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
}

// VerificationListItem 认证列表项
type VerificationListItem struct {
	VerificationID  string     `json:"verification_id"`
	UserID          string     `json:"user_id"`
	Status          string     `json:"status"`
	SubmittedAt     time.Time  `json:"submitted_at"`
	VerifiedAt      *time.Time `json:"verified_at,omitempty"`
	RejectedAt      *time.Time `json:"rejected_at,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
	// 脱敏后的信息
	MaskedRealName string `json:"masked_real_name,omitempty"`
	MaskedIDNumber string `json:"masked_id_number,omitempty"`
}

// PendingVerificationsResponse 待审核认证列表响应
type PendingVerificationsResponse struct {
	Items   []*VerificationListItem `json:"items"`
	Total   int64                   `json:"total"`
	Offset  int                     `json:"offset"`
	Limit   int                     `json:"limit"`
	HasMore bool                    `json:"has_more"`
}

// BatchVerifyResponse 批量审核响应
type BatchVerifyResponse struct {
	ProcessedCount int      `json:"processed_count"`
	SuccessCount   int      `json:"success_count"`
	FailedCount    int      `json:"failed_count"`
	FailedIDs      []string `json:"failed_ids,omitempty"`
	Message        string   `json:"message"`
}

// VerificationStatsResponse 认证统计响应
type VerificationStatsResponse struct {
	TotalSubmitted int64 `json:"total_submitted"`
	PendingCount   int64 `json:"pending_count"`
	VerifiedCount  int64 `json:"verified_count"`
	RejectedCount  int64 `json:"rejected_count"`
	ExpiredCount   int64 `json:"expired_count"`
}
