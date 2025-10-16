package infrastructure

import (
	"fmt"

	aclInfra "moeserver/shared/infrastructure/acl"
	"moeserver/shared/infrastructure/config"
	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/totp"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// TOTPServiceProvider TOTP服务提供者
type TOTPServiceProvider struct {
	container container.Container
	logger    aclInfra.Logger
}

// NewTOTPServiceProvider 创建TOTP服务提供者
func NewTOTPServiceProvider(cont container.Container, logger aclInfra.Logger) *TOTPServiceProvider {
	return &TOTPServiceProvider{
		container: cont,
		logger:    logger,
	}
}

// RegisterServices 注册TOTP相关服务
func (provider *TOTPServiceProvider) RegisterServices() error {
	// 注册TOTP配置
	err := provider.container.RegisterSingleton("shared.totp_config", func() interface{} {
		configManager := provider.container.Get("shared.config").(*config.Manager)

		// 从配置管理器获取TOTP配置
		totpConfig := totp.DefaultTOTPConfig()

		// 从配置文件或环境变量覆盖默认配置
		if issuer := configManager.GetString("totp.issuer"); issuer != "" {
			totpConfig.Issuer = issuer
		}

		if algorithm := configManager.GetString("totp.algorithm"); algorithm != "" {
			totpConfig.Algorithm = algorithm
		}

		if digits := configManager.GetInt("totp.digits"); digits > 0 {
			totpConfig.Digits = digits
		}

		if period := configManager.GetInt("totp.period"); period > 0 {
			totpConfig.Period = period
		}

		if skew := configManager.GetInt("totp.skew"); skew >= 0 {
			totpConfig.Skew = skew
		}

		if maxAttempts := configManager.GetInt("totp.max_attempts_per_minute"); maxAttempts > 0 {
			totpConfig.MaxAttemptsPerMinute = maxAttempts
		}

		if lockoutDuration := configManager.GetDuration("totp.lockout_duration"); lockoutDuration > 0 {
			totpConfig.LockoutDuration = lockoutDuration
		}

		if recoveryCodesCount := configManager.GetInt("totp.recovery_codes_count"); recoveryCodesCount > 0 {
			totpConfig.RecoveryCodesCount = recoveryCodesCount
		}

		if recoveryCodeLength := configManager.GetInt("totp.recovery_code_length"); recoveryCodeLength > 0 {
			totpConfig.RecoveryCodeLength = recoveryCodeLength
		}

		if cacheTTL := configManager.GetDuration("totp.cache_ttl"); cacheTTL > 0 {
			totpConfig.CacheTTL = cacheTTL
		}

		if statusCacheTTL := configManager.GetDuration("totp.status_cache_ttl"); statusCacheTTL > 0 {
			totpConfig.StatusCacheTTL = statusCacheTTL
		}

		// 必需的加密密钥
		if encryptionKey := configManager.GetString("totp.secret_encryption_key"); encryptionKey != "" {
			totpConfig.SecretEncryptionKey = encryptionKey
		}

		// 验证配置
		if err := totpConfig.Validate(); err != nil {
			provider.logger.Error("Invalid TOTP configuration", aclInfra.NewField("error", err))
			// 使用默认配置但记录警告
			totpConfig = totp.DefaultTOTPConfig()
			// 仍然需要设置加密密钥
			if encryptionKey := configManager.GetString("totp.secret_encryption_key"); encryptionKey != "" {
				totpConfig.SecretEncryptionKey = encryptionKey
			}
		}

		return totpConfig
	})
	if err != nil {
		return fmt.Errorf("failed to register TOTP config: %w", err)
	}

	// 注册TOTP仓储
	err = provider.container.RegisterSingleton("shared.totp_repository", func() interface{} {
		db := provider.container.Get("database").(*gorm.DB)
		return totp.NewPostgresTOTPRepository(db)
	})
	if err != nil {
		return fmt.Errorf("failed to register TOTP repository: %w", err)
	}

	// 注册TOTP缓存
	err = provider.container.RegisterSingleton("shared.totp_cache", func() interface{} {
		// 获取Redis客户端（假设已经在其他地方注册）
		redisClient := provider.container.Get("cache.redis_client").(*redis.Client)
		totpConfig := provider.container.Get("shared.totp_config").(*totp.TOTPConfig)
		return totp.NewTOTPCache(redisClient, totpConfig)
	})
	if err != nil {
		return fmt.Errorf("failed to register TOTP cache: %w", err)
	}

	// 注册加密服务
	err = provider.container.RegisterSingleton("shared.totp_crypto_service", func() interface{} {
		totpConfig := provider.container.Get("shared.totp_config").(*totp.TOTPConfig)
		cryptoService, err := totp.NewAESCryptoService(totpConfig.SecretEncryptionKey)
		if err != nil {
			provider.logger.Error("Failed to create TOTP crypto service", aclInfra.NewField("error", err))
			panic(fmt.Sprintf("failed to create TOTP crypto service: %v", err))
		}
		return cryptoService
	})
	if err != nil {
		return fmt.Errorf("failed to register TOTP crypto service: %w", err)
	}

	// 注册TOTP服务
	err = provider.container.RegisterSingleton("shared.totp_service", func() interface{} {
		totpConfig := provider.container.Get("shared.totp_config").(*totp.TOTPConfig)
		totpRepository := provider.container.Get("shared.totp_repository").(totp.TOTPRepository)
		totpCache := provider.container.Get("shared.totp_cache").(totp.TOTPCache)
		cryptoService := provider.container.Get("shared.totp_crypto_service").(totp.CryptoService)

		return totp.NewTOTPService(totpConfig, totpRepository, totpCache, cryptoService, provider.logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register TOTP service: %w", err)
	}

	provider.logger.Info("TOTP services registered successfully")
	return nil
}

// GetServiceName 获取服务提供者名称
func (provider *TOTPServiceProvider) GetServiceName() string {
	return "totp"
}

// GetDependencies 获取依赖的服务提供者
func (provider *TOTPServiceProvider) GetDependencies() []string {
	return []string{"shared", "cache"}
}

// Boot 启动服务（执行初始化逻辑）
func (provider *TOTPServiceProvider) Boot() error {
	// 这里可以执行一些启动后的初始化工作
	// 例如：验证数据库表是否存在、缓存连接测试等

	totpConfig := provider.container.Get("shared.totp_config").(*totp.TOTPConfig)
	provider.logger.Info("TOTP service provider booted",
		aclInfra.NewField("issuer", totpConfig.Issuer),
		aclInfra.NewField("algorithm", totpConfig.Algorithm),
		aclInfra.NewField("digits", totpConfig.Digits),
		aclInfra.NewField("period", totpConfig.Period))

	return nil
}
