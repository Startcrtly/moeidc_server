package application

import (
	"fmt"
	"time"
)

// LoginRequest 登录请求
// @Description 用户登录请求参数
type LoginRequest struct {
	// Username 用户名或邮箱
	Username string `json:"username" validate:"required" example:"john_doe"`
	// Password 密码
	Password string `json:"password" validate:"required" example:"password123"`
	// ClientIP 客户端IP地址（从请求上下文获取）
	ClientIP string `json:"-" swaggerignore:"true"`
	// UserAgent 用户代理字符串（从请求头获取）
	UserAgent string `json:"-" swaggerignore:"true"`
	// DeviceID 设备ID（可选）
	DeviceID string `json:"device_id,omitempty" example:"device123"`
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

// RegisterRequest 注册请求
// @Description 用户注册请求参数
type RegisterRequest struct {
	// Username 用户名
	Username string `json:"username" validate:"required" example:"john_doe"`
	// Email 邮箱地址
	Email string `json:"email" validate:"required,email" example:"john@example.com"`
	// Password 密码（至少6个字符）
	Password string `json:"password" validate:"required,min=6" example:"password123"`
}

// Validate 验证注册请求
func (r *RegisterRequest) Validate() error {
	if r.Username == "" {
		return fmt.Errorf("用户名不能为空")
	}
	
	if r.Email == "" {
		return fmt.Errorf("邮箱不能为空")
	}
	
	if r.Password == "" {
		return fmt.Errorf("密码不能为空")
	}
	
	if len(r.Password) < 6 {
		return fmt.Errorf("密码长度至少为6个字符")
	}
	
	return nil
}

// LoginResponse 登录响应
// @Description 用户登录成功后的响应数据
type LoginResponse struct {
	// SessionID 会话ID
	SessionID string `json:"session_id" example:"sess_550e8400-e29b-41d4-a716-446655440000"`
	// User 用户信息
	User *UserDTO `json:"user"`
	// ExpiresAt 过期时间
	ExpiresAt time.Time `json:"expires_at" example:"2023-12-31T23:59:59Z"`
}

// UserDTO 用户DTO
// @Description 用户信息数据传输对象
type UserDTO struct {
	// ID 用户唯一标识
	ID string `json:"id" example:"user_550e8400-e29b-41d4-a716-446655440000"`
	// Username 用户名
	Username string `json:"username" example:"john_doe"`
	// Email 邮箱地址
	Email string `json:"email" example:"john@example.com"`
	// Roles 用户角色列表
	Roles []string `json:"roles" example:"[\"User (普通用户)\"]"`
	// IsActive 用户是否激活
	IsActive bool `json:"is_active" example:"true"`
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

// ChangePasswordRequest 修改密码请求
// @Description 修改用户密码的请求参数
type ChangePasswordRequest struct {
	// OldPassword 旧密码
	OldPassword string `json:"old_password" validate:"required" example:"old_password123"`
	// NewPassword 新密码
	NewPassword string `json:"new_password" validate:"required,min=6" example:"new_password123"`
}

// Validate 验证修改密码请求
func (r *ChangePasswordRequest) Validate() error {
	if r.OldPassword == "" {
		return fmt.Errorf("旧密码不能为空")
	}
	
	if r.NewPassword == "" {
		return fmt.Errorf("新密码不能为空")
	}
	
	if len(r.NewPassword) < 6 {
		return fmt.Errorf("新密码长度至少为6个字符")
	}
	
	if r.OldPassword == r.NewPassword {
		return fmt.Errorf("新密码必须与旧密码不同")
	}
	
	return nil
}

// UpdateProfileRequest 更新档案请求
// @Description 更新用户档案的请求参数
type UpdateProfileRequest struct {
	// Email 邮箱地址
	Email string `json:"email" validate:"email" example:"newemail@example.com"`
}

// Validate 验证更新档案请求
func (r *UpdateProfileRequest) Validate() error {
	// 邮箱验证在应用服务中处理
	return nil
}

// SessionListResponse 会话列表响应
type SessionListResponse struct {
	Sessions []*SessionDTO `json:"sessions"`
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