package application

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// ExtractTokenFromRequest 从Authorization头或Cookie中提取JWT令牌
func ExtractTokenFromRequest(c *gin.Context) (string, error) {
	// 首先尝试从Authorization头获取令牌
	authHeader := c.GetHeader("Authorization")
	if authHeader != "" {
		// 检查Bearer令牌格式
		if len(authHeader) > 7 && strings.HasPrefix(authHeader, "Bearer ") {
			token := strings.TrimSpace(authHeader[7:])
			if token != "" {
				return token, nil
			}
		}
		// 检查Authorization头中的直接令牌（无Bearer前缀）
		token := strings.TrimSpace(authHeader)
		if token != "" {
			return token, nil
		}
	}

	// 尝试从X-Auth-Token头获取令牌
	if token := c.GetHeader("X-Auth-Token"); token != "" {
		return strings.TrimSpace(token), nil
	}

	// 尝试从Cookie获取令牌
	if token, err := c.Cookie("auth_token"); err == nil && token != "" {
		return strings.TrimSpace(token), nil
	}

	// 尝试从jwt Cookie获取令牌（备用Cookie名称）
	if token, err := c.Cookie("jwt"); err == nil && token != "" {
		return strings.TrimSpace(token), nil
	}

	return "", fmt.Errorf("请求中未找到JWT令牌")
}

// ParseAndValidateToken 使用提供的JWT服务解析和验证JWT令牌
func ParseAndValidateToken(tokenString string, jwtService JWTService) (*JWTClaims, error) {
	if tokenString == "" {
		return nil, fmt.Errorf("令牌字符串不能为空")
	}

	if jwtService == nil {
		return nil, fmt.Errorf("JWT服务不能为空")
	}

	// 使用JWT服务验证令牌
	claims, err := jwtService.ValidateToken(tokenString)
	if err != nil {
		return nil, fmt.Errorf("令牌验证失败: %w", err)
	}

	// 额外的验证检查
	if claims == nil {
		return nil, fmt.Errorf("令牌声明为空")
	}

	if claims.UserID == "" {
		return nil, fmt.Errorf("令牌缺少用户ID")
	}

	if claims.Username == "" {
		return nil, fmt.Errorf("令牌缺少用户名")
	}

	// 检查用户是否激活
	if !claims.IsActive {
		return nil, fmt.Errorf("用户账户未激活")
	}

	return claims, nil
}

// IsTokenExpired 检查JWT令牌是否已过期
func IsTokenExpired(claims *JWTClaims) bool {
	if claims == nil {
		return true
	}

	// 检查ExpiresAt是否设置并与当前时间比较
	if claims.ExpiresAt == 0 {
		// 如果没有设置过期时间，出于安全考虑认为已过期
		return true
	}

	expirationTime := time.Unix(claims.ExpiresAt, 0)
	return time.Now().After(expirationTime)
}

// RefreshTokenIfNeeded 如果令牌接近过期则刷新令牌
// 如果刷新则返回新的令牌字符串，如果不需要刷新则返回空字符串，或返回错误
func RefreshTokenIfNeeded(c *gin.Context, claims *JWTClaims, jwtService JWTService) error {
	if claims == nil {
		return fmt.Errorf("声明不能为空")
	}

	if jwtService == nil {
		return fmt.Errorf("JWT服务不能为空")
	}

	// 检查令牌是否接近过期（2小时内）
	refreshThreshold := time.Duration(2) * time.Hour
	expirationTime := time.Unix(claims.ExpiresAt, 0)
	timeUntilExpiration := time.Until(expirationTime)

	// 如果令牌在阈值内过期，则刷新它
	if timeUntilExpiration <= refreshThreshold && timeUntilExpiration > 0 {
		// 提取原始令牌以进行刷新
		originalToken, err := ExtractTokenFromRequest(c)
		if err != nil {
			return fmt.Errorf("提取原始令牌进行刷新失败: %w", err)
		}

		// 使用JWT服务刷新令牌
		newToken, err := jwtService.RefreshToken(originalToken)
		if err != nil {
			return fmt.Errorf("刷新令牌失败: %w", err)
		}

		// 在响应头中设置新令牌供客户端使用
		c.Header("X-New-Auth-Token", newToken)

		// 可选择也将其设置为Cookie
		c.SetCookie("auth_token", newToken, int(time.Hour*24/time.Second), "/", "", false, true)
	}

	return nil
}

// ExtractAndValidateTokenFromRequest 是一个便利函数，结合了令牌提取和验证
func ExtractAndValidateTokenFromRequest(c *gin.Context, jwtService JWTService) (*JWTClaims, error) {
	// 从请求中提取令牌
	token, err := ExtractTokenFromRequest(c)
	if err != nil {
		return nil, fmt.Errorf("令牌提取失败: %w", err)
	}

	// 解析和验证令牌
	claims, err := ParseAndValidateToken(token, jwtService)
	if err != nil {
		return nil, fmt.Errorf("令牌验证失败: %w", err)
	}

	// 检查令牌是否过期
	if IsTokenExpired(claims) {
		return nil, fmt.Errorf("令牌已过期")
	}

	return claims, nil
}

// GetTokenExpirationTime 从JWT声明中提取过期时间
func GetTokenExpirationTime(claims *JWTClaims) (time.Time, error) {
	if claims == nil {
		return time.Time{}, fmt.Errorf("声明不能为空")
	}

	if claims.ExpiresAt == 0 {
		return time.Time{}, fmt.Errorf("令牌没有过期时间")
	}

	return time.Unix(claims.ExpiresAt, 0), nil
}

// GetTokenIssuedTime 从JWT声明中提取签发时间
func GetTokenIssuedTime(claims *JWTClaims) (time.Time, error) {
	if claims == nil {
		return time.Time{}, fmt.Errorf("声明不能为空")
	}

	if claims.IssuedAt == 0 {
		return time.Time{}, fmt.Errorf("令牌没有签发时间")
	}

	return time.Unix(claims.IssuedAt, 0), nil
}

// ValidateTokenClaims performs additional validation on JWT claims beyond basic parsing
func ValidateTokenClaims(claims *JWTClaims) error {
	if claims == nil {
		return fmt.Errorf("claims cannot be nil")
	}

	// Validate required fields
	if claims.UserID == "" {
		return fmt.Errorf("user ID is required")
	}

	if claims.Username == "" {
		return fmt.Errorf("username is required")
	}

	// Validate timestamps
	if claims.ExpiresAt == 0 {
		return fmt.Errorf("expiration time is required")
	}

	if claims.IssuedAt == 0 {
		return fmt.Errorf("issued time is required")
	}

	// Check if issued time is not in the future
	issuedTime := time.Unix(claims.IssuedAt, 0)
	if issuedTime.After(time.Now().Add(time.Minute)) { // Allow 1 minute clock skew
		return fmt.Errorf("token issued time is in the future")
	}

	// Check if expiration time is after issued time
	expirationTime := time.Unix(claims.ExpiresAt, 0)
	if expirationTime.Before(issuedTime) {
		return fmt.Errorf("token expiration time is before issued time")
	}

	return nil
}
