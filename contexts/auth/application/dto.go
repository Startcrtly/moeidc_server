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
	UserID      string   `json:"user_id"`
	Username    string   `json:"username"`
	Email       string   `json:"email"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	IsActive    bool     `json:"is_active"`
	ExpiresAt   int64    `json:"expires_at"`
	IssuedAt    int64    `json:"issued_at"`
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
