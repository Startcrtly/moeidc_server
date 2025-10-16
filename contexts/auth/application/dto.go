package application

import (
	"fmt"
	"time"
)

// LoginRequest 登录请求
type LoginRequest struct {
	// Username 用户名或邮箱
	Username string `json:"username" validate:"required"`
	// Password 密码
	Password string `json:"password" validate:"required"`
	// ClientIP 客户端IP地址（从请求上下文获取）
	ClientIP string `json:"-"`
	// UserAgent 用户代理字符串（从请求头获取）
	UserAgent string `json:"-"`
	// DeviceID 设备ID（可选）
	DeviceID string `json:"device_id,omitempty"`
}

// Validate 验证登录请求
func (r *LoginRequest) Validate() error {
	if r.Username == "" {
		return fmt.Errorf("用户名不能为空")
	}

	if r.Password == "" {
		return fmt.Errorf("密码不能为空")
	}

	return nil
}

// LoginResponse 登录响应
type LoginResponse struct {
	// SessionID 会话ID
	SessionID string `json:"session_id"`
	// User 用户信息
	User *UserDTO `json:"user"`
	// ExpiresAt 过期时间
	ExpiresAt time.Time `json:"expires_at"`
	// RequiresTwoFactor 是否需要双因子认证
	RequiresTwoFactor bool `json:"requires_two_factor,omitempty"`
	// TwoFactorSessionID 双因子认证会话ID
	TwoFactorSessionID string `json:"two_factor_session_id,omitempty"`
}

// UserDTO 用户DTO
type UserDTO struct {
	// ID 用户唯一标识
	ID string `json:"id"`
	// Username 用户名
	Username string `json:"username"`
	// Email 邮箱地址
	Email string `json:"email"`
	// Roles 用户角色列表
	Roles []string `json:"roles"`
	// IsActive 用户是否激活
	IsActive bool `json:"is_active"`
}

// JWTClaims JWT声明
type JWTClaims struct {
	UserID             string   `json:"user_id"`
	Username           string   `json:"username"`
	Email              string   `json:"email"`
	Roles              []string `json:"roles"`
	Permissions        []string `json:"permissions"`
	IsActive           bool     `json:"is_active"`
	TwoFactorCompleted bool     `json:"two_factor_completed"`
	TOTPEnabled        bool     `json:"totp_enabled"`
	ExpiresAt          int64    `json:"expires_at"`
	IssuedAt           int64    `json:"issued_at"`
}

// SessionInfo 会话信息
type SessionInfo struct {
	SessionID string     `json:"session_id"`
	User      *UserDTO   `json:"user"`
	JWTToken  string     `json:"-"` // 不返回给前端
	ExpiresAt time.Time  `json:"expires_at"`
	Claims    *JWTClaims `json:"-"` // 不返回给前端
}

// SessionDTO 会话DTO
type SessionDTO struct {
	SessionID  string     `json:"session_id"`
	ClientInfo ClientInfo `json:"client_info"`
	ExpiresAt  time.Time  `json:"expires_at"`
	IsActive   bool       `json:"is_active"`
	CreatedAt  time.Time  `json:"created_at"`
}

// ClientInfo 客户端信息
type ClientInfo struct {
	IPAddress string `json:"ip_address"`
	UserAgent string `json:"user_agent"`
	DeviceID  string `json:"device_id,omitempty"`
}

// ValidateSessionRequest 验证会话请求
type ValidateSessionRequest struct {
	SessionID string `json:"session_id" validate:"required"`
}

// Validate 验证会话验证请求
func (r *ValidateSessionRequest) Validate() error {
	if r.SessionID == "" {
		return fmt.Errorf("会话ID不能为空")
	}
	return nil
}

// RefreshSessionRequest 刷新会话请求
type RefreshSessionRequest struct {
	SessionID string `json:"session_id" validate:"required"`
}

// Validate 验证刷新会话请求
func (r *RefreshSessionRequest) Validate() error {
	if r.SessionID == "" {
		return fmt.Errorf("会话ID不能为空")
	}
	return nil
}

// LogoutRequest 登出请求
type LogoutRequest struct {
	SessionID string `json:"session_id" validate:"required"`
}

// Validate 验证登出请求
func (r *LogoutRequest) Validate() error {
	if r.SessionID == "" {
		return fmt.Errorf("会话ID不能为空")
	}
	return nil
}

// GetUserSessionsRequest 获取用户会话请求
type GetUserSessionsRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// Validate 验证获取用户会话请求
func (r *GetUserSessionsRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	return nil
}

// GetUserSessionsResponse 获取用户会话响应
type GetUserSessionsResponse struct {
	Sessions []*SessionDTO `json:"sessions"`
}

// InvalidateUserSessionsRequest 使用户会话失效请求
type InvalidateUserSessionsRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// Validate 验证使用户会话失效请求
func (r *InvalidateUserSessionsRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	return nil
}

// AuthenticatedUser 认证用户信息
type AuthenticatedUser struct {
	// ID 用户唯一标识
	ID string `json:"id"`
	// Username 用户名
	Username string `json:"username"`
	// Email 邮箱地址
	Email string `json:"email"`
	// IsActive 用户是否激活
	IsActive bool `json:"is_active"`
}

// SetupTOTPRequest 设置TOTP请求
type SetupTOTPRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// Validate 验证设置TOTP请求
func (r *SetupTOTPRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	return nil
}

// SetupTOTPResponse 设置TOTP响应
type SetupTOTPResponse struct {
	Secret    string `json:"secret"`
	QRCodeURL string `json:"qr_code_url"`
	QRCode    []byte `json:"qr_code"`
	Issuer    string `json:"issuer"`
	Account   string `json:"account"`
}

// VerifyTOTPSetupRequest 验证TOTP设置请求
type VerifyTOTPSetupRequest struct {
	UserID string `json:"user_id" validate:"required"`
	Secret string `json:"secret" validate:"required"`
	Code   string `json:"code" validate:"required"`
}

// Validate 验证TOTP设置验证请求
func (r *VerifyTOTPSetupRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	if r.Secret == "" {
		return fmt.Errorf("TOTP密钥不能为空")
	}
	if r.Code == "" {
		return fmt.Errorf("验证码不能为空")
	}
	return nil
}

// DisableTOTPRequest 禁用TOTP请求
type DisableTOTPRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// Validate 验证禁用TOTP请求
func (r *DisableTOTPRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	return nil
}

// ValidateTOTPCodeRequest 验证TOTP代码请求
type ValidateTOTPCodeRequest struct {
	UserID string `json:"user_id" validate:"required"`
	Code   string `json:"code" validate:"required"`
}

// Validate 验证TOTP代码验证请求
func (r *ValidateTOTPCodeRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	if r.Code == "" {
		return fmt.Errorf("验证码不能为空")
	}
	return nil
}

// ValidateTOTPCodeResponse 验证TOTP代码响应
type ValidateTOTPCodeResponse struct {
	Valid     bool      `json:"valid"`
	UserID    string    `json:"user_id"`
	Timestamp time.Time `json:"timestamp"`
}

// ValidateRecoveryCodeRequest 验证恢复代码请求
type ValidateRecoveryCodeRequest struct {
	UserID string `json:"user_id" validate:"required"`
	Code   string `json:"code" validate:"required"`
}

// Validate 验证恢复代码验证请求
func (r *ValidateRecoveryCodeRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	if r.Code == "" {
		return fmt.Errorf("恢复代码不能为空")
	}
	return nil
}

// ValidateRecoveryCodeResponse 验证恢复代码响应
type ValidateRecoveryCodeResponse struct {
	Valid  bool   `json:"valid"`
	UserID string `json:"user_id"`
}

// GenerateRecoveryCodesRequest 生成恢复代码请求
type GenerateRecoveryCodesRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// Validate 验证生成恢复代码请求
func (r *GenerateRecoveryCodesRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	return nil
}

// GenerateRecoveryCodesResponse 生成恢复代码响应
type GenerateRecoveryCodesResponse struct {
	Codes  []string `json:"codes"`
	UserID string   `json:"user_id"`
}

// GetTOTPStatusRequest 获取TOTP状态请求
type GetTOTPStatusRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// Validate 验证获取TOTP状态请求
func (r *GetTOTPStatusRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	return nil
}

// GetTOTPStatusResponse 获取TOTP状态响应
type GetTOTPStatusResponse struct {
	UserID           string     `json:"user_id"`
	Enabled          bool       `json:"enabled"`
	BackupCodesCount int        `json:"backup_codes_count"`
	LastUsedAt       *time.Time `json:"last_used_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// TwoFactorLoginRequest 双因子认证登录请求
type TwoFactorLoginRequest struct {
	SessionID string `json:"session_id" validate:"required"`
	Code      string `json:"code" validate:"required"`
	CodeType  string `json:"code_type" validate:"required"` // "totp" 或 "recovery"
}

// Validate 验证双因子认证登录请求
func (r *TwoFactorLoginRequest) Validate() error {
	if r.SessionID == "" {
		return fmt.Errorf("会话ID不能为空")
	}
	if r.Code == "" {
		return fmt.Errorf("验证码不能为空")
	}
	if r.CodeType != "totp" && r.CodeType != "recovery" {
		return fmt.Errorf("验证码类型必须是 'totp' 或 'recovery'")
	}
	return nil
}

// TwoFactorLoginResponse 双因子认证登录响应
type TwoFactorLoginResponse struct {
	SessionID string    `json:"session_id"`
	User      *UserDTO  `json:"user"`
	ExpiresAt time.Time `json:"expires_at"`
}

// UserTOTPPolicyInfo 用户TOTP策略信息
type UserTOTPPolicyInfo struct {
	UserID      string `json:"user_id"`
	PolicyType  string `json:"policy_type"`
	IsRequired  bool   `json:"is_required"`
	IsEnforced  bool   `json:"is_enforced"`
	TOTPEnabled bool   `json:"totp_enabled"`
	Description string `json:"description"`
	CanLogin    bool   `json:"can_login"`
}

// GetUserTOTPPolicyRequest 获取用户TOTP策略请求
type GetUserTOTPPolicyRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// Validate 验证获取用户TOTP策略请求
func (r *GetUserTOTPPolicyRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	return nil
}

// ValidateUserTOTPComplianceRequest 验证用户TOTP合规性请求
type ValidateUserTOTPComplianceRequest struct {
	UserID string `json:"user_id" validate:"required"`
}

// Validate 验证用户TOTP合规性请求
func (r *ValidateUserTOTPComplianceRequest) Validate() error {
	if r.UserID == "" {
		return fmt.Errorf("用户ID不能为空")
	}
	return nil
}
