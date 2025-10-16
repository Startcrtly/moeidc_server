package application

import (
	"time"
)

// JWTService JWT服务接口
type JWTService interface {
	// GenerateToken 生成JWT令牌
	GenerateToken(userID, username, email string, roles, permissions []string, isActive bool, expiresAt time.Time) (string, error)

	// GenerateTokenWithTwoFactor 生成包含双因子认证状态的JWT令牌
	GenerateTokenWithTwoFactor(userID, username, email string, roles, permissions []string, isActive, twoFactorCompleted, totpEnabled bool, expiresAt time.Time) (string, error)

	// ValidateToken 验证JWT令牌
	ValidateToken(tokenString string) (*JWTClaims, error)

	// RefreshToken 刷新JWT令牌
	RefreshToken(tokenString string) (string, error)

	// ExtractClaims 提取JWT声明（不验证签名）
	ExtractClaims(tokenString string) (*JWTClaims, error)

	// GetTokenExpiration 获取令牌过期时间
	GetTokenExpiration(tokenString string) (time.Time, error)
}
