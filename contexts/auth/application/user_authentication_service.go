package application

import (
	"context"
	"time"

	userApp "moeserver/contexts/user/application"
	userDomain "moeserver/contexts/user/domain"
	sharedDomain "moeserver/shared/domain"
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
	securityLogger SecurityLogger // 可选的安全日志服务
}

// NewUserAuthenticationService 创建用户认证服务
func NewUserAuthenticationService(
	userRepository userDomain.UserRepository,
	passwordHasher userApp.PasswordHasher,
) UserAuthenticationService {
	return &UserAuthenticationServiceImpl{
		userRepository: userRepository,
		passwordHasher: passwordHasher,
		securityLogger: nil, // 可以通过依赖注入设置
	}
}

// NewUserAuthenticationServiceWithSecurity 创建带安全日志的用户认证服务
func NewUserAuthenticationServiceWithSecurity(
	userRepository userDomain.UserRepository,
	passwordHasher userApp.PasswordHasher,
	securityLogger SecurityLogger,
) UserAuthenticationService {
	return &UserAuthenticationServiceImpl{
		userRepository: userRepository,
		passwordHasher: passwordHasher,
		securityLogger: securityLogger,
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
		// 记录失败的登录尝试
		if recordErr := s.recordFailedLoginAttempt(ctx, user.ID()); recordErr != nil {
			// 记录错误但不影响主流程
			// TODO: 添加日志记录
		}
		return nil, sharedDomain.NewUnauthorizedError("Invalid credentials")
	}

	// 记录成功的登录
	if err := s.recordSuccessfulLogin(ctx, user.ID()); err != nil {
		// 记录错误但不影响主流程
		// TODO: 添加日志记录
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
		// 如果无法获取失败尝试次数，记录错误但允许继续
		// TODO: 添加日志记录
		return nil
	}

	// 如果在锁定时间窗口内失败次数过多，账户被锁定
	if failedAttempts >= MaxLoginAttempts {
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
			// 可以要求用户重置密码，但这里我们只是记录
			// TODO: 添加日志记录长期未登录用户
		}
	}

	// TODO: 当用户聚合根添加密码修改时间字段后，实现真正的密码过期检查
	// if user.PasswordChangedAt() != nil {
	//     if time.Since(*user.PasswordChangedAt()) > PasswordMaxAge {
	//         return sharedDomain.NewUnauthorizedError("Invalid credentials")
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
		// 如果无法获取失败尝试次数，记录错误但允许继续
		// TODO: 添加日志记录
		return nil
	}

	// 如果失败次数超过限制，拒绝登录
	if failedAttempts >= MaxLoginAttempts {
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
