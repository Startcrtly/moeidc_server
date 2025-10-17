package application

import (
	"context"
	"time"

	userApp "moeserver/internal/contexts/user/application"
	userDomain "moeserver/internal/contexts/user/domain"
	sharedDomain "moeserver/shared/domain"
	sharedLogging "moeserver/shared/infrastructure/logging"
)

// 安全配置常量
const (
	// MaxLoginAttempts 最大登录尝试次数 - 超过此次数将触发账户锁定
	MaxLoginAttempts = 5
	// LoginAttemptWindow 登录尝试时间窗口 - 在此时间内计算失败次数
	LoginAttemptWindow = 15 * time.Minute
	// AccountLockDuration 账户锁定持续时间 - 账户被锁定的时间长度
	AccountLockDuration = 30 * time.Minute
	// PasswordMaxAge 密码最大有效期 - 密码超过此时间需要更新
	PasswordMaxAge = 90 * 24 * time.Hour // 90天
)

// SecurityLogger 安全日志接口
// 用于记录和查询用户登录安全相关的事件
type SecurityLogger interface {
	// RecordFailedAttempt 记录失败的登录尝试
	RecordFailedAttempt(ctx context.Context, userID string, timestamp time.Time) error
	// RecordSuccessfulLogin 记录成功的登录
	RecordSuccessfulLogin(ctx context.Context, userID string, timestamp time.Time) error
	// GetFailedAttempts 获取指定时间以来的失败登录次数
	GetFailedAttempts(ctx context.Context, userID string, since time.Time) (int, error)
	// ClearFailedAttempts 清除用户的失败登录记录
	ClearFailedAttempts(ctx context.Context, userID string) error
}

// UserAuthenticationServiceImpl 用户认证服务实现
type UserAuthenticationServiceImpl struct {
	userRepository userDomain.UserRepository
	passwordHasher userApp.PasswordHasher
	securityLogger SecurityLogger       // 可选的安全日志服务
	logger         sharedLogging.Logger // 日志记录器
}

// NewUserAuthenticationService 创建用户认证服务
func NewUserAuthenticationService(
	userRepository userDomain.UserRepository,
	passwordHasher userApp.PasswordHasher,
	logger sharedLogging.Logger,
) UserAuthenticationService {
	return &UserAuthenticationServiceImpl{
		userRepository: userRepository,
		passwordHasher: passwordHasher,
		securityLogger: nil, // 可以通过依赖注入设置
		logger:         logger,
	}
}

// NewUserAuthenticationServiceWithSecurity 创建带安全日志的用户认证服务
func NewUserAuthenticationServiceWithSecurity(
	userRepository userDomain.UserRepository,
	passwordHasher userApp.PasswordHasher,
	securityLogger SecurityLogger,
	logger sharedLogging.Logger,
) UserAuthenticationService {
	return &UserAuthenticationServiceImpl{
		userRepository: userRepository,
		passwordHasher: passwordHasher,
		securityLogger: securityLogger,
		logger:         logger,
	}
}

// ValidateCredentials 验证用户凭据
func (s *UserAuthenticationServiceImpl) ValidateCredentials(ctx context.Context, username, password string) (*AuthenticatedUser, error) {
	// 输入验证
	if username == "" {
		return nil, sharedDomain.NewUnauthorizedError("Invalid credentials")
	}

	if password == "" {
		return nil, sharedDomain.NewUnauthorizedError("Invalid credentials")
	}

	// 尝试通过用户名获取用户
	user, err := s.userRepository.FindByUsername(ctx, username)
	if err != nil {
		// 映射用户上下文错误到认证错误
		return nil, s.mapUserContextError(err)
	}

	// 验证用户安全状态（包括激活状态等）
	if err := s.validateUserSecurity(user); err != nil {
		return nil, err
	}

	// 验证密码
	if err := s.passwordHasher.Verify(password, user.PasswordHash().HashedValue()); err != nil {
		// 提取客户端信息用于日志记录
		clientIP, userAgent := extractClientInfo(ctx)

		// 记录认证失败日志
		s.logger.Warn("User authentication failed - invalid password",
			sharedLogging.NewField("username", maskSensitiveInfo(username)),
			sharedLogging.NewField("user_id", user.ID()),
			sharedLogging.NewField("client_ip", clientIP),
			sharedLogging.NewField("user_agent", userAgent),
			sharedLogging.NewField("failure_reason", "invalid_password"),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)

		// 记录失败的登录尝试
		if recordErr := s.recordFailedLoginAttempt(ctx, user.ID()); recordErr != nil {
			// 记录安全日志记录错误
			s.logger.Error("Failed to record failed login attempt",
				sharedLogging.NewField("user_id", user.ID()),
				sharedLogging.NewField("error", recordErr.Error()),
				sharedLogging.NewField("timestamp", time.Now().UTC()),
			)
		}
		return nil, sharedDomain.NewUnauthorizedError("Invalid credentials")
	}

	// 提取客户端信息用于审计日志
	clientIP, userAgent := extractClientInfo(ctx)

	// 记录成功登录的审计日志
	s.logger.Info("User authentication successful",
		sharedLogging.NewField("user_id", user.ID()),
		sharedLogging.NewField("username", user.Username().Value()),
		sharedLogging.NewField("email", maskEmail(user.Email().Value())),
		sharedLogging.NewField("client_ip", clientIP),
		sharedLogging.NewField("user_agent", userAgent),
		sharedLogging.NewField("login_time", time.Now().UTC()),
		sharedLogging.NewField("is_active", user.IsActive()),
	)

	// 记录成功的登录
	if err := s.recordSuccessfulLogin(ctx, user.ID()); err != nil {
		// 记录安全日志记录错误
		s.logger.Error("Failed to record successful login",
			sharedLogging.NewField("user_id", user.ID()),
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
	}

	// 创建认证用户对象
	authenticatedUser := &AuthenticatedUser{
		ID:       user.ID(),
		Username: user.Username().Value(),
		Email:    user.Email().Value(),
		IsActive: user.IsActive(),
	}

	return authenticatedUser, nil
}

// mapUserContextError 映射用户上下文错误到认证上下文错误
// 实现安全措施：使用通用错误消息防止用户名枚举攻击
func (s *UserAuthenticationServiceImpl) mapUserContextError(err error) error {
	switch {
	case sharedDomain.IsNotFoundError(err):
		// 用户不存在，返回通用的认证失败错误以防止用户名枚举
		return sharedDomain.NewUnauthorizedError("Invalid credentials")
	case sharedDomain.IsValidationError(err):
		// 验证错误，返回通用的认证失败错误
		return sharedDomain.NewUnauthorizedError("Invalid credentials")
	case sharedDomain.IsBusinessRuleError(err):
		// 业务规则错误，返回通用的认证失败错误
		return sharedDomain.NewUnauthorizedError("Invalid credentials")
	case sharedDomain.IsAlreadyExistsError(err):
		// 已存在错误，返回通用的认证失败错误
		return sharedDomain.NewUnauthorizedError("Invalid credentials")
	default:
		// 其他错误（如数据库连接问题），返回基础设施错误
		return sharedDomain.NewInfrastructureError("Authentication service unavailable")
	}
}

// validateUserSecurity 验证用户安全状态
func (s *UserAuthenticationServiceImpl) validateUserSecurity(user *userDomain.User) error {
	// 验证用户是否激活
	if !user.IsActive() {
		// 返回通用错误消息，不暴露用户状态信息
		return sharedDomain.NewUnauthorizedError("Invalid credentials")
	}

	// 检查账户锁定状态
	if err := s.checkAccountLockStatus(user); err != nil {
		return err
	}

	// 检查密码过期状态
	if err := s.checkPasswordExpiration(user); err != nil {
		return err
	}

	// 检查登录尝试次数限制
	if err := s.checkLoginAttemptLimits(user); err != nil {
		return err
	}

	return nil
}

// checkAccountLockStatus 检查账户锁定状态
func (s *UserAuthenticationServiceImpl) checkAccountLockStatus(user *userDomain.User) error {
	// 如果没有安全日志服务，无法检查锁定状态
	if s.securityLogger == nil {
		return nil
	}

	// 检查用户是否因为过多失败尝试而应该被锁定
	since := time.Now().Add(-AccountLockDuration)
	failedAttempts, err := s.securityLogger.GetFailedAttempts(context.Background(), user.ID(), since)
	if err != nil {
		// 记录安全检查错误
		s.logger.Error("Failed to check account lock status",
			sharedLogging.NewField("user_id", user.ID()),
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("check_type", "account_lock_status"),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return nil
	}

	// 如果在锁定时间窗口内失败次数过多，账户被锁定
	if failedAttempts >= MaxLoginAttempts {
		s.logger.Warn("Account locked due to excessive failed attempts",
			sharedLogging.NewField("user_id", user.ID()),
			sharedLogging.NewField("failed_attempts", failedAttempts),
			sharedLogging.NewField("max_attempts", MaxLoginAttempts),
			sharedLogging.NewField("lock_duration_minutes", int(AccountLockDuration.Minutes())),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return sharedDomain.NewUnauthorizedError("Invalid credentials")
	}

	return nil
}

// checkPasswordExpiration 检查密码过期状态
func (s *UserAuthenticationServiceImpl) checkPasswordExpiration(user *userDomain.User) error {
	// 注意：当前用户聚合根可能没有密码修改时间字段
	// 这里提供一个基础的检查框架，实际实现需要扩展用户聚合根

	// 如果用户聚合根有最后登录时间，可以基于此进行简单的过期检查
	if user.LastLoginAt() != nil {
		// 如果用户很长时间没有登录，可能需要重置密码
		inactiveThreshold := 180 * 24 * time.Hour // 180天未登录
		if time.Since(*user.LastLoginAt()) > inactiveThreshold {
			// 记录长期未登录用户的警告
			s.logger.Warn("User has been inactive for extended period",
				sharedLogging.NewField("user_id", user.ID()),
				sharedLogging.NewField("last_login", user.LastLoginAt().UTC()),
				sharedLogging.NewField("inactive_days", int(time.Since(*user.LastLoginAt()).Hours()/24)),
				sharedLogging.NewField("inactive_threshold_days", int(inactiveThreshold.Hours()/24)),
				sharedLogging.NewField("recommendation", "password_reset_required"),
				sharedLogging.NewField("timestamp", time.Now().UTC()),
			)
		}
	}

	// 检查密码是否过期（当用户聚合根支持密码修改时间字段时启用）
	// 目前暂时跳过密码过期检查，等待用户聚合根添加相关字段
	// if user.PasswordChangedAt() != nil {
	//     const PasswordMaxAge = 90 * 24 * time.Hour // 90天
	//     if time.Since(*user.PasswordChangedAt()) > PasswordMaxAge {
	//         s.logger.Warn("User password has expired",
	//             infrastructure.Field{Key: "user_id", Value: user.ID()},
	//             infrastructure.Field{Key: "username", Value: user.Username().Value()},
	//         )
	//         return sharedDomain.NewUnauthorizedError("Password has expired")
	//     }
	// }

	return nil
}

// checkLoginAttemptLimits 检查登录尝试次数限制
func (s *UserAuthenticationServiceImpl) checkLoginAttemptLimits(user *userDomain.User) error {
	// 如果没有安全日志服务，跳过检查
	if s.securityLogger == nil {
		return nil
	}

	// 检查用户在指定时间窗口内的失败登录次数
	since := time.Now().Add(-LoginAttemptWindow)
	failedAttempts, err := s.securityLogger.GetFailedAttempts(context.Background(), user.ID(), since)
	if err != nil {
		// 记录安全检查错误
		s.logger.Error("Failed to check login attempt limits",
			sharedLogging.NewField("user_id", user.ID()),
			sharedLogging.NewField("error", err.Error()),
			sharedLogging.NewField("check_type", "login_attempt_limits"),
			sharedLogging.NewField("window_minutes", int(LoginAttemptWindow.Minutes())),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return nil
	}

	// 如果失败次数超过限制，拒绝登录
	if failedAttempts >= MaxLoginAttempts {
		s.logger.Warn("Login attempt blocked due to rate limiting",
			sharedLogging.NewField("user_id", user.ID()),
			sharedLogging.NewField("failed_attempts", failedAttempts),
			sharedLogging.NewField("max_attempts", MaxLoginAttempts),
			sharedLogging.NewField("window_minutes", int(LoginAttemptWindow.Minutes())),
			sharedLogging.NewField("timestamp", time.Now().UTC()),
		)
		return sharedDomain.NewUnauthorizedError("Invalid credentials")
	}

	return nil
}

// recordFailedLoginAttempt 记录失败的登录尝试
func (s *UserAuthenticationServiceImpl) recordFailedLoginAttempt(ctx context.Context, userID string) error {
	// 如果没有安全日志服务，跳过记录
	if s.securityLogger == nil {
		return nil
	}

	// 记录失败的登录尝试
	timestamp := time.Now()
	return s.securityLogger.RecordFailedAttempt(ctx, userID, timestamp)
}

// recordSuccessfulLogin 记录成功的登录
func (s *UserAuthenticationServiceImpl) recordSuccessfulLogin(ctx context.Context, userID string) error {
	// 如果没有安全日志服务，跳过记录
	if s.securityLogger == nil {
		return nil
	}

	// 记录成功的登录
	timestamp := time.Now()
	if err := s.securityLogger.RecordSuccessfulLogin(ctx, userID, timestamp); err != nil {
		return err
	}

	// 清除失败登录尝试计数
	return s.securityLogger.ClearFailedAttempts(ctx, userID)
}

// maskSensitiveInfo 脱敏敏感信息（使用专用脱敏器）
func maskSensitiveInfo(info string) string {
	masker := NewSensitiveDataMasker()
	return masker.MaskUsername(info)
}

// maskEmail 脱敏邮箱地址
func maskEmail(email string) string {
	masker := NewSensitiveDataMasker()
	return masker.MaskEmail(email)
}

// extractClientInfo 从上下文中提取客户端信息
func extractClientInfo(ctx context.Context) (ip string, userAgent string) {
	// 尝试从上下文中提取客户端信息
	if clientIP := ctx.Value("client_ip"); clientIP != nil {
		if ipStr, ok := clientIP.(string); ok {
			ip = ipStr
		}
	}

	if ua := ctx.Value("user_agent"); ua != nil {
		if uaStr, ok := ua.(string); ok {
			userAgent = uaStr
		}
	}

	// 如果无法从上下文获取，使用默认值
	if ip == "" {
		ip = "unknown"
	}
	if userAgent == "" {
		userAgent = "unknown"
	}

	return ip, userAgent
}
