package encryption

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"moeserver/internal/contexts/identity_verification/domain"
	sharedDomain "moeserver/shared/domain"
)

// AESEncryptionService AES-256-GCM加密服务实现
type AESEncryptionService struct {
	keyManager domain.KeyManager
}

// NewAESEncryptionService 创建AES加密服务
func NewAESEncryptionService(keyManager domain.KeyManager) *AESEncryptionService {
	return &AESEncryptionService{
		keyManager: keyManager,
	}
}

// EncryptData 加密数据
func (s *AESEncryptionService) EncryptData(ctx context.Context, plaintext string) (ciphertext string, keyVersion int, err error) {
	if plaintext == "" {
		return "", 0, sharedDomain.NewValidationError("plaintext cannot be empty")
	}

	// 获取当前密钥和版本
	key, err := s.keyManager.GetCurrentKey(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("failed to get current key: %w", err)
	}

	keyVersion, err = s.keyManager.GetCurrentVersion(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("failed to get current key version: %w", err)
	}

	// 创建AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", 0, fmt.Errorf("failed to create AES cipher: %w", err)
	}

	// 创建GCM模式
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", 0, fmt.Errorf("failed to create GCM: %w", err)
	}

	// 生成随机nonce
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", 0, fmt.Errorf("failed to generate nonce: %w", err)
	}

	// 加密数据
	ciphertextBytes := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// Base64编码
	ciphertext = base64.StdEncoding.EncodeToString(ciphertextBytes)

	return ciphertext, keyVersion, nil
}

// DecryptData 解密数据
func (s *AESEncryptionService) DecryptData(ctx context.Context, ciphertext string, keyVersion int) (plaintext string, err error) {
	if ciphertext == "" {
		return "", sharedDomain.NewValidationError("ciphertext cannot be empty")
	}

	if keyVersion <= 0 {
		return "", sharedDomain.NewValidationError("key version must be positive")
	}

	// 验证密钥版本
	if err := s.ValidateKeyVersion(ctx, keyVersion); err != nil {
		return "", err
	}

	// 获取指定版本的密钥
	key, err := s.keyManager.GetKey(ctx, keyVersion)
	if err != nil {
		return "", fmt.Errorf("failed to get key for version %d: %w", keyVersion, err)
	}

	// Base64解码
	ciphertextBytes, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64 ciphertext: %w", err)
	}

	// 创建AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create AES cipher: %w", err)
	}

	// 创建GCM模式
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// 检查密文长度
	nonceSize := gcm.NonceSize()
	if len(ciphertextBytes) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	// 提取nonce和密文
	nonce, ciphertextData := ciphertextBytes[:nonceSize], ciphertextBytes[nonceSize:]

	// 解密数据
	plaintextBytes, err := gcm.Open(nil, nonce, ciphertextData, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt data: %w", err)
	}

	return string(plaintextBytes), nil
}

// GetCurrentKeyVersion 获取当前密钥版本
func (s *AESEncryptionService) GetCurrentKeyVersion(ctx context.Context) (int, error) {
	return s.keyManager.GetCurrentVersion(ctx)
}

// RotateKey 轮换密钥
func (s *AESEncryptionService) RotateKey(ctx context.Context) error {
	_, err := s.keyManager.CreateNewKey(ctx)
	if err != nil {
		return fmt.Errorf("failed to rotate key: %w", err)
	}
	return nil
}

// ValidateKeyVersion 验证密钥版本是否有效
func (s *AESEncryptionService) ValidateKeyVersion(ctx context.Context, keyVersion int) error {
	if keyVersion <= 0 {
		return sharedDomain.NewValidationError("key version must be positive")
	}

	valid, err := s.keyManager.IsValidVersion(ctx, keyVersion)
	if err != nil {
		return fmt.Errorf("failed to validate key version: %w", err)
	}

	if !valid {
		return sharedDomain.NewValidationError(fmt.Sprintf("invalid key version: %d", keyVersion))
	}

	return nil
}
