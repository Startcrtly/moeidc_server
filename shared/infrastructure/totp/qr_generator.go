package totp

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"

	"github.com/skip2/go-qrcode"
)

// QRCodeGenerator 二维码生成器接口
type QRCodeGenerator interface {
	GenerateQRCode(secret, issuer, accountName string) ([]byte, error)
	GenerateQRCodeURL(secret, issuer, accountName string) (string, error)
	GenerateQRCodePNG(secret, issuer, accountName string, size int) ([]byte, error)
}

// qrCodeGenerator 二维码生成器实现
type qrCodeGenerator struct {
	config *TOTPConfig
}

// NewQRCodeGenerator 创建二维码生成器
func NewQRCodeGenerator(config *TOTPConfig) QRCodeGenerator {
	return &qrCodeGenerator{
		config: config,
	}
}

// GenerateQRCode 生成TOTP二维码（PNG格式）
func (g *qrCodeGenerator) GenerateQRCode(secret, issuer, accountName string) ([]byte, error) {
	return g.GenerateQRCodePNG(secret, issuer, accountName, 256)
}

// GenerateQRCodeURL 生成TOTP二维码URL
func (g *qrCodeGenerator) GenerateQRCodeURL(secret, issuer, accountName string) (string, error) {
	// 构建标准TOTP URL格式
	// otpauth://totp/Issuer:AccountName?secret=SECRET&issuer=Issuer&algorithm=SHA1&digits=6&period=30
	url := fmt.Sprintf(
		"otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=%s&digits=%d&period=%d",
		issuer,
		accountName,
		secret,
		issuer,
		g.config.Algorithm,
		g.config.Digits,
		g.config.Period,
	)

	return url, nil
}

// GenerateQRCodePNG 生成指定大小的PNG格式二维码
func (g *qrCodeGenerator) GenerateQRCodePNG(secret, issuer, accountName string, size int) ([]byte, error) {
	// 生成TOTP URL
	url, err := g.GenerateQRCodeURL(secret, issuer, accountName)
	if err != nil {
		return nil, fmt.Errorf("failed to generate QR code URL: %w", err)
	}

	// 生成二维码
	qr, err := qrcode.New(url, qrcode.Medium)
	if err != nil {
		return nil, fmt.Errorf("failed to create QR code: %w", err)
	}

	// 设置二维码大小
	qr.DisableBorder = false

	// 生成PNG图像
	img := qr.Image(size)

	// 将图像编码为PNG字节数组
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("failed to encode PNG: %w", err)
	}

	return buf.Bytes(), nil
}

// ValidateQRCodeParameters 验证二维码参数
func (g *qrCodeGenerator) ValidateQRCodeParameters(secret, issuer, accountName string) error {
	if secret == "" {
		return fmt.Errorf("secret cannot be empty")
	}

	if issuer == "" {
		return fmt.Errorf("issuer cannot be empty")
	}

	if accountName == "" {
		return fmt.Errorf("account name cannot be empty")
	}

	// 验证密钥格式
	generator := NewTOTPGenerator(g.config)
	if err := generator.ValidateSecretFormat(secret); err != nil {
		return fmt.Errorf("invalid secret format: %w", err)
	}

	return nil
}

// GetQRCodeDataURL 生成Base64编码的数据URL
func (g *qrCodeGenerator) GetQRCodeDataURL(secret, issuer, accountName string, size int) (string, error) {
	// 验证参数
	if err := g.ValidateQRCodeParameters(secret, issuer, accountName); err != nil {
		return "", err
	}

	// 生成PNG二维码
	pngData, err := g.GenerateQRCodePNG(secret, issuer, accountName, size)
	if err != nil {
		return "", err
	}

	// 转换为Base64数据URL
	dataURL := fmt.Sprintf("data:image/png;base64,%s",
		base64.StdEncoding.EncodeToString(pngData))

	return dataURL, nil
}
