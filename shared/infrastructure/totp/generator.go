package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"hash"
	"math"
	"strings"
	"time"
)

// TOTPGenerator TOTP代码生成器
type TOTPGenerator struct {
	config *TOTPConfig
}

// NewTOTPGenerator 创建TOTP生成器
func NewTOTPGenerator(config *TOTPConfig) *TOTPGenerator {
	return &TOTPGenerator{
		config: config,
	}
}

// GenerateSecret 生成TOTP密钥
func (g *TOTPGenerator) GenerateSecret() (string, error) {
	// 生成32字节随机密钥
	secret := make([]byte, SecretLength)
	_, err := rand.Read(secret)
	if err != nil {
		return "", fmt.Errorf("failed to generate random secret: %w", err)
	}

	// 使用Base32编码
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret), nil
}

// GenerateCode 生成TOTP验证码
func (g *TOTPGenerator) GenerateCode(secret string, timestamp time.Time) (string, error) {
	// 解码Base32密钥
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", fmt.Errorf("invalid secret format: %w", err)
	}

	// 计算时间计数器
	counter := uint64(timestamp.Unix()) / uint64(g.config.Period)

	// 生成HOTP代码
	code, err := g.generateHOTP(key, counter)
	if err != nil {
		return "", fmt.Errorf("failed to generate HOTP: %w", err)
	}

	return code, nil
}

// GenerateCodeAtTime 在指定时间生成TOTP验证码
func (g *TOTPGenerator) GenerateCodeAtTime(secret string, timestamp time.Time) (string, error) {
	return g.GenerateCode(secret, timestamp)
}

// GenerateCurrentCode 生成当前时间的TOTP验证码
func (g *TOTPGenerator) GenerateCurrentCode(secret string) (string, error) {
	return g.GenerateCode(secret, time.Now())
}

// GenerateQRCodeURL 生成TOTP二维码URL
func (g *TOTPGenerator) GenerateQRCodeURL(secret, issuer, accountName string) string {
	// 构建标准TOTP URL格式
	// otpauth://totp/Issuer:AccountName?secret=SECRET&issuer=Issuer&algorithm=SHA1&digits=6&period=30
	return fmt.Sprintf(
		"otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=%s&digits=%d&period=%d",
		issuer,
		accountName,
		secret,
		issuer,
		g.config.Algorithm,
		g.config.Digits,
		g.config.Period,
	)
}

// generateHOTP 生成HOTP代码（RFC 4226）
func (g *TOTPGenerator) generateHOTP(key []byte, counter uint64) (string, error) {
	// 将计数器转换为8字节大端序
	counterBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(counterBytes, counter)

	// 选择哈希算法
	var hasher hash.Hash
	switch g.config.Algorithm {
	case "SHA1":
		hasher = hmac.New(sha1.New, key)
	case "SHA256":
		hasher = hmac.New(sha256.New, key)
	case "SHA512":
		hasher = hmac.New(sha512.New, key)
	default:
		hasher = hmac.New(sha1.New, key)
	}

	// 计算HMAC
	hasher.Write(counterBytes)
	hash := hasher.Sum(nil)

	// 动态截断（RFC 4226 Section 5.4）
	offset := hash[len(hash)-1] & 0x0F
	truncatedHash := binary.BigEndian.Uint32(hash[offset:offset+4]) & 0x7FFFFFFF

	// 生成指定位数的代码
	code := truncatedHash % uint32(math.Pow10(g.config.Digits))

	// 格式化为指定位数的字符串（前导零填充）
	return fmt.Sprintf(fmt.Sprintf("%%0%dd", g.config.Digits), code), nil
}

// GetTimeWindows 获取指定时间的时间窗口列表
func (g *TOTPGenerator) GetTimeWindows(timestamp time.Time) []int64 {
	currentWindow := timestamp.Unix() / int64(g.config.Period)
	windows := make([]int64, 0, 2*g.config.Skew+1)

	// 添加当前窗口和前后偏移窗口
	for i := -g.config.Skew; i <= g.config.Skew; i++ {
		windows = append(windows, currentWindow+int64(i))
	}

	return windows
}

// ValidateSecretFormat 验证密钥格式
func (g *TOTPGenerator) ValidateSecretFormat(secret string) error {
	if secret == "" {
		return fmt.Errorf("secret cannot be empty")
	}

	// 尝试解码Base32
	_, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		return fmt.Errorf("invalid Base32 secret format: %w", err)
	}

	return nil
}