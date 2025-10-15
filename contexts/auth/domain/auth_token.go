package domain

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"moeserver/shared/domain"
)

// AuthToken 认证令牌值对象
type AuthToken struct {
	value     string
	tokenType TokenType
	expiresAt time.Time
}

// TokenType 令牌类型
type TokenType string

const (
	JWTTokenType     TokenType = "JWT"
	RefreshTokenType TokenType = "REFRESH"
	AccessTokenType  TokenType = "ACCESS"
)

// NewAuthToken 创建新的认证令牌
func NewAuthToken(value string, tokenType TokenType, expiresAt time.Time) (*AuthToken, error) {
	if value == "" {
		return nil, domain.NewValidationError("token value cannot be empty")
	}

	if tokenType == "" {
		return nil, domain.NewValidationError("token type cannot be empty")
	}

	if expiresAt.Before(time.Now()) {
		return nil, domain.NewValidationError("expiration time must be in the future")
	}

	// 验证令牌格式
	if err := validateTokenFormat(value, tokenType); err != nil {
		return nil, err
	}

	return &AuthToken{
		value:     value,
		tokenType: tokenType,
		expiresAt: expiresAt,
	}, nil
}

// NewJWTToken 创建JWT令牌
func NewJWTToken(value string, expiresAt time.Time) (*AuthToken, error) {
	return NewAuthToken(value, JWTTokenType, expiresAt)
}

// NewRefreshToken 创建刷新令牌
func NewRefreshToken(value string, expiresAt time.Time) (*AuthToken, error) {
	return NewAuthToken(value, RefreshTokenType, expiresAt)
}

// GenerateRefreshToken 生成刷新令牌
func GenerateRefreshToken(expiresAt time.Time) (*AuthToken, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return nil, fmt.Errorf("failed to generate random bytes: %w", err)
	}
	
	tokenValue := hex.EncodeToString(bytes)
	return NewRefreshToken(tokenValue, expiresAt)
}

// Value 获取令牌值
func (t *AuthToken) Value() string {
	return t.value
}

// TokenType 获取令牌类型
func (t *AuthToken) TokenType() TokenType {
	return t.tokenType
}

// ExpiresAt 获取过期时间
func (t *AuthToken) ExpiresAt() time.Time {
	return t.expiresAt
}

// IsExpired 检查令牌是否过期
func (t *AuthToken) IsExpired() bool {
	return time.Now().After(t.expiresAt)
}

// IsValid 检查令牌是否有效
func (t *AuthToken) IsValid() bool {
	return !t.IsExpired() && t.value != ""
}

// String 实现Stringer接口
func (t *AuthToken) String() string {
	// 为了安全，不返回完整的令牌值
	if len(t.value) > 10 {
		return fmt.Sprintf("%s...%s", t.value[:5], t.value[len(t.value)-5:])
	}
	return "[PROTECTED]"
}

// Equals 比较两个令牌是否相等
func (t *AuthToken) Equals(other domain.ValueObject) bool {
	if otherToken, ok := other.(*AuthToken); ok {
		return t.value == otherToken.value && 
			   t.tokenType == otherToken.tokenType &&
			   t.expiresAt.Equal(otherToken.expiresAt)
	}
	return false
}

// Hash 获取令牌哈希值（用于黑名单等场景）
func (t *AuthToken) Hash() string {
	// 这里可以使用更复杂的哈希算法
	return fmt.Sprintf("%x", []byte(t.value))
}

// validateTokenFormat 验证令牌格式
func validateTokenFormat(value string, tokenType TokenType) error {
	switch tokenType {
	case JWTTokenType:
		// JWT令牌应该有三个部分，用点分隔
		parts := strings.Split(value, ".")
		if len(parts) != 3 {
			return domain.NewValidationError("invalid JWT token format")
		}
	case RefreshTokenType:
		// 刷新令牌应该是十六进制字符串
		if len(value) < 32 {
			return domain.NewValidationError("refresh token too short")
		}
		if _, err := hex.DecodeString(value); err != nil {
			return domain.NewValidationError("invalid refresh token format")
		}
	case AccessTokenType:
		// 访问令牌的基本长度检查
		if len(value) < 16 {
			return domain.NewValidationError("access token too short")
		}
	default:
		return domain.NewValidationError("unsupported token type")
	}
	
	return nil
}

// TokenBlacklist 令牌黑名单值对象
type TokenBlacklist struct {
	tokenHash string
	expiresAt time.Time
	reason    string
}

// NewTokenBlacklist 创建令牌黑名单条目
func NewTokenBlacklist(tokenHash string, expiresAt time.Time, reason string) (*TokenBlacklist, error) {
	if tokenHash == "" {
		return nil, domain.NewValidationError("token hash cannot be empty")
	}

	if expiresAt.Before(time.Now()) {
		return nil, domain.NewValidationError("expiration time must be in the future")
	}

	return &TokenBlacklist{
		tokenHash: tokenHash,
		expiresAt: expiresAt,
		reason:    reason,
	}, nil
}

// TokenHash 获取令牌哈希
func (b *TokenBlacklist) TokenHash() string {
	return b.tokenHash
}

// ExpiresAt 获取过期时间
func (b *TokenBlacklist) ExpiresAt() time.Time {
	return b.expiresAt
}

// Reason 获取加入黑名单的原因
func (b *TokenBlacklist) Reason() string {
	return b.reason
}

// IsExpired 检查黑名单条目是否过期
func (b *TokenBlacklist) IsExpired() bool {
	return time.Now().After(b.expiresAt)
}

// String 实现Stringer接口
func (b *TokenBlacklist) String() string {
	return fmt.Sprintf("TokenBlacklist{hash=%s, reason=%s}", b.tokenHash[:8]+"...", b.reason)
}

// Equals 比较两个黑名单条目是否相等
func (b *TokenBlacklist) Equals(other domain.ValueObject) bool {
	if otherBlacklist, ok := other.(*TokenBlacklist); ok {
		return b.tokenHash == otherBlacklist.tokenHash
	}
	return false
}