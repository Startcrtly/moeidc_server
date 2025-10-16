package infrastructure

import (
	"fmt"
	"time"

	"moeserver/internal/contexts/auth/application"
	sharedLogging "moeserver/shared/infrastructure/logging"

	"github.com/golang-jwt/jwt/v5"
)

// JWTService JWT服务实现
type JWTService struct {
	secretKey     []byte
	issuer        string
	tokenDuration time.Duration
	logger        sharedLogging.Logger
}

// JWTClaims JWT声明
type JWTClaims struct {
	UserID      string   `json:"user_id"`
	Username    string   `json:"username"`
	Email       string   `json:"email"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	IsActive    bool     `json:"is_active"`
	jwt.RegisteredClaims
}

// NewJWTService 创建JWT服务
func NewJWTService(secretKey, issuer string, tokenDuration time.Duration, logger sharedLogging.Logger) *JWTService {
	return &JWTService{
		secretKey:     []byte(secretKey),
		issuer:        issuer,
		tokenDuration: tokenDuration,
		logger:        logger,
	}
}

// GenerateToken 生成JWT令牌（包含权限信息）
func (s *JWTService) GenerateToken(userID string, username string, email string, roles []string, permissions []string, isActive bool, expiresAt time.Time) (string, error) {
	// 验证必要参数
	if userID == "" {
		return "", fmt.Errorf("用户ID不能为空")
	}

	if username == "" {
		return "", fmt.Errorf("用户名不能为空")
	}

	// 设置默认值
	if roles == nil {
		roles = []string{}
	}

	if permissions == nil {
		permissions = []string{}
	}

	claims := &JWTClaims{
		UserID:      userID,
		Username:    username,
		Email:       email,
		Roles:       roles,
		Permissions: permissions,
		IsActive:    isActive,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    s.issuer,
			Subject:   userID,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(s.secretKey)
	if err != nil {
		s.logger.Error("Failed to sign JWT token",
			sharedLogging.NewField("user_id", userID),
			sharedLogging.NewField("username", username),
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("issuer", s.issuer),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return "", fmt.Errorf("签名JWT令牌失败: %w", err)
	}

	return tokenString, nil
}

// ValidateToken 验证JWT令牌
func (s *JWTService) ValidateToken(tokenString string) (*application.JWTClaims, error) {
	// 检查令牌是否为空
	if tokenString == "" {
		return nil, fmt.Errorf("JWT令牌不能为空")
	}

	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			s.logger.Error("Unexpected JWT signing method",
				sharedLogging.NewField("method", token.Header["alg"]),
				sharedLogging.NewField("expected", "HMAC"),
				sharedLogging.NewField("timestamp", time.Now().UTC()),
			)
			return nil, fmt.Errorf("意外的签名方法: %v", token.Header["alg"])
		}
		return s.secretKey, nil
	})

	if err != nil {
		s.logger.Error("Failed to parse JWT token",
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("token_length", len(tokenString)),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return nil, fmt.Errorf("解析令牌失败: %w", err)
	}

	if !token.Valid {
		s.logger.Warn("Invalid JWT token received",
			sharedLogging.NewField("token_length", len(tokenString)),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return nil, fmt.Errorf("无效的令牌")
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok {
		s.logger.Error("Invalid JWT token claims type",
			sharedLogging.NewField("claims_type", fmt.Sprintf("%T", token.Claims)),
			sharedLogging.NewField("expected_type", "*JWTClaims"),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return nil, fmt.Errorf("无效的令牌声明")
	}

	// 验证必要字段
	if claims.UserID == "" {
		s.logger.Error("JWT token missing required user ID",
			sharedLogging.NewField("username", claims.Username),
			sharedLogging.NewField("email", claims.Email),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return nil, fmt.Errorf("令牌缺少用户ID")
	}

	if claims.Username == "" {
		s.logger.Error("JWT token missing required username",
			sharedLogging.NewField("user_id", claims.UserID),
			sharedLogging.NewField("email", claims.Email),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return nil, fmt.Errorf("令牌缺少用户名")
	}

	// 转换为应用层的JWTClaims
	return &application.JWTClaims{
		UserID:      claims.UserID,
		Username:    claims.Username,
		Email:       claims.Email,
		Roles:       claims.Roles,
		Permissions: claims.Permissions,
		IsActive:    claims.IsActive,
		ExpiresAt:   claims.ExpiresAt.Unix(),
		IssuedAt:    claims.IssuedAt.Unix(),
	}, nil
}

// RefreshToken 刷新JWT令牌
func (s *JWTService) RefreshToken(tokenString string) (string, error) {
	// 解析现有令牌
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (any, error) {
		return s.secretKey, nil
	})

	if err != nil {
		s.logger.Error("Failed to parse token for refresh",
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("token_length", len(tokenString)),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return "", fmt.Errorf("failed to parse token: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok {
		s.logger.Error("Invalid token claims during refresh",
			sharedLogging.NewField("claims_type", fmt.Sprintf("%T", token.Claims)),
			sharedLogging.NewField("expected_type", "*JWTClaims"),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return "", fmt.Errorf("invalid token claims")
	}

	// 生成新的令牌
	newExpiresAt := time.Now().Add(s.tokenDuration)
	return s.GenerateToken(claims.UserID, claims.Username, claims.Email, claims.Roles, claims.Permissions, claims.IsActive, newExpiresAt)
}

// ExtractClaims 提取JWT声明（不验证签名）
func (s *JWTService) ExtractClaims(tokenString string) (*application.JWTClaims, error) {
	// 检查令牌是否为空
	if tokenString == "" {
		return nil, fmt.Errorf("JWT令牌不能为空")
	}

	token, _, err := new(jwt.Parser).ParseUnverified(tokenString, &JWTClaims{})
	if err != nil {
		return nil, fmt.Errorf("解析令牌失败: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok {
		return nil, fmt.Errorf("无效的令牌声明")
	}

	// 转换为应用层的JWTClaims
	return &application.JWTClaims{
		UserID:      claims.UserID,
		Username:    claims.Username,
		Email:       claims.Email,
		Roles:       claims.Roles,
		Permissions: claims.Permissions,
		IsActive:    claims.IsActive,
		ExpiresAt:   claims.ExpiresAt.Unix(),
		IssuedAt:    claims.IssuedAt.Unix(),
	}, nil
}

// GetTokenExpiration 获取令牌过期时间
func (s *JWTService) GetTokenExpiration(tokenString string) (time.Time, error) {
	// 检查令牌是否为空
	if tokenString == "" {
		return time.Time{}, fmt.Errorf("JWT令牌不能为空")
	}

	token, _, err := new(jwt.Parser).ParseUnverified(tokenString, &JWTClaims{})
	if err != nil {
		return time.Time{}, fmt.Errorf("解析令牌失败: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok {
		return time.Time{}, fmt.Errorf("无效的令牌声明")
	}

	if claims.ExpiresAt == nil {
		return time.Time{}, fmt.Errorf("令牌没有过期时间")
	}

	return claims.ExpiresAt.Time, nil
}
