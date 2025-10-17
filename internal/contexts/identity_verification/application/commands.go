package application

import (
	"time"
)

// SubmitVerificationCommand 提交实名认证命令
type SubmitVerificationCommand struct {
	UserID      string    `json:"user_id" validate:"required"`
	RealName    string    `json:"real_name" validate:"required"`
	IDNumber    string    `json:"id_number" validate:"required"`
	IPAddress   string    `json:"ip_address"`
	UserAgent   string    `json:"user_agent"`
	RequestID   string    `json:"request_id"`
	SubmittedAt time.Time `json:"submitted_at"`
}

// VerifyIdentityCommand 审核实名认证命令
type VerifyIdentityCommand struct {
	VerificationID string    `json:"verification_id" validate:"required"`
	VerifierID     string    `json:"verifier_id" validate:"required"`
	Action         string    `json:"action" validate:"required,oneof=approve reject"`
	Reason         string    `json:"reason"` // 拒绝时必填
	IPAddress      string    `json:"ip_address"`
	UserAgent      string    `json:"user_agent"`
	RequestID      string    `json:"request_id"`
	ProcessedAt    time.Time `json:"processed_at"`
}

// BatchVerifyCommand 批量审核命令
type BatchVerifyCommand struct {
	VerificationIDs []string  `json:"verification_ids" validate:"required,min=1"`
	VerifierID      string    `json:"verifier_id" validate:"required"`
	Action          string    `json:"action" validate:"required,oneof=approve reject"`
	Reason          string    `json:"reason"` // 拒绝时必填
	IPAddress       string    `json:"ip_address"`
	UserAgent       string    `json:"user_agent"`
	RequestID       string    `json:"request_id"`
	ProcessedAt     time.Time `json:"processed_at"`
}

// GetVerificationStatusQuery 查询认证状态
type GetVerificationStatusQuery struct {
	UserID    string `json:"user_id" validate:"required"`
	RequestID string `json:"request_id"`
}

// GetPendingVerificationsQuery 查询待审核认证列表
type GetPendingVerificationsQuery struct {
	Offset    int    `json:"offset" validate:"min=0"`
	Limit     int    `json:"limit" validate:"min=1,max=100"`
	RequestID string `json:"request_id"`
}

// SearchVerificationsByNameQuery 根据姓名搜索认证记录
type SearchVerificationsByNameQuery struct {
	RealName  string `json:"real_name" validate:"required"`
	Offset    int    `json:"offset" validate:"min=0"`
	Limit     int    `json:"limit" validate:"min=1,max=100"`
	RequestID string `json:"request_id"`
}
