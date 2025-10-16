// Package application contains the auth context application layer
package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"moeserver/internal/contexts/auth/domain"
	rbacApp "moeserver/internal/contexts/rbac/application"
	shareddomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/persistence"
)

// AuthService 认证服务
type AuthService struct {
	sessionRepo          domain.SessionRepository
	twoFactorSessionRepo domain.TwoFactorSessionRepository
	tokenBlacklistRepo   domain.TokenBlacklistRepository
	jwtService           JWTService
	totpAuthService      *TOTPAuthService
	uow                  persistence.UnitOfWork
	eventBus             events.EventBus
	cache                infrastructure.Cache
	rbacACL              RBACPermissionService     // 通过防腐层访问RBAC服务
	userAuthService      UserAuthenticationService // 用户认证服务
	totpPolicyService    rbacApp.TOTPPolicyService // TOTP策略服务
}

// NewAuthService 创建认证服务
func NewAuthService(
	sessionRepo domain.SessionRepository,
	twoFactorSessionRepo domain.TwoFactorSessionRepository,
	tokenBlacklistRepo domain.TokenBlacklistRepository,
	jwtService JWTService,
	totpAuthService *TOTPAuthService,
	uow persistence.UnitOfWork,
	eventBus events.EventBus,
	cache infrastructure.Cache,
	rbacACL RBACPermissionService,
	userAuthService UserAuthenticationService,
	totpPolicyService rbacApp.TOTPPolicyService,
) *AuthService {
	return &AuthService{
		sessionRepo:          sessionRepo,
		twoFactorSessionRepo: twoFactorSessionRepo,
		tokenBlacklistRepo:   tokenBlacklistRepo,
		jwtService:           jwtService,
		totpAuthService:      totpAuthService,
		uow:                  uow,
		eventBus:             eventBus,
		cache:                cache,
		rbacACL:              rbacACL,
		userAuthService:      userAuthService,
		totpPolicyService:    totpPolicyService,
	}
}

// Login 用户登录
func (s *AuthService) Login(ctx context.Context, request *LoginRequest) (*LoginResponse, error) {
	// 验证请求
	if err := request.Validate(); err != nil {
		return nil, shareddomain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return nil, fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			err := s.uow.Rollback(ctx)
			if err != nil {
				return
			}
			panic(r)
		}
	}()

	// 验证用户凭据
	authenticatedUser, err := s.userAuthService.ValidateCredentials(ctx, request.Username, request.Password)
	if err != nil {
		// 确保事务回滚，但保留原始认证错误
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			// 记录回滚错误但返回原始认证错误
			fmt.Printf("事务回滚失败: %v\n", rollbackErr)
		}
		// 返回适当的认证错误响应
		return nil, s.handleAuthenticationError(err)
	}

	userID := authenticatedUser.ID
	username := authenticatedUser.Username
	email := authenticatedUser.Email

	// 通过RBAC防腐层获取用户权限信息
	userPermissions, err := s.rbacACL.GetUserPermissionsForAuth(ctx, userID)
	if err != nil {
		// 确保事务回滚，但保留原始错误
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			fmt.Printf("事务回滚失败: %v\n", rollbackErr)
		}
		// 权限获取失败应该返回基础设施错误
		return nil, shareddomain.NewInfrastructureError("权限服务暂时不可用")
	}

	roles := userPermissions.Roles
	permissions := userPermissions.Permissions

	// 检查用户是否启用了TOTP
	totpStatus, err := s.totpAuthService.GetTOTPStatus(ctx, &GetTOTPStatusRequest{UserID: userID})
	if err != nil {
		// TOTP状态检查失败不应该阻止登录，记录错误但继续
		fmt.Printf("检查TOTP状态失败: %v\n", err)
	}

	totpEnabled := totpStatus != nil && totpStatus.Enabled

	// 检查强制TOTP策略
	if err := s.checkMandatoryTOTPPolicy(ctx, userID, totpEnabled); err != nil {
		// 确保事务回滚
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			fmt.Printf("事务回滚失败: %v\n", rollbackErr)
		}
		return nil, err
	}

	// 如果用户启用了TOTP，创建双因子认证会话
	if totpEnabled {
		return s.createTwoFactorSession(ctx, userID, username, email, roles, permissions, authenticatedUser.IsActive, request)
	}

	// 用户未启用TOTP，按原有流程生成JWT令牌
	expiresAt := time.Now().Add(24 * time.Hour) // 24小时过期
	jwtToken, err := s.jwtService.GenerateTokenWithTwoFactor(userID, username, email, roles, permissions, true, false, false, expiresAt)
	if err != nil {
		// 确保事务回滚
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			fmt.Printf("事务回滚失败: %v\n", rollbackErr)
		}
		// JWT生成失败是基础设施问题
		return nil, shareddomain.NewInfrastructureError("令牌生成服务暂时不可用")
	}

	// 生成会话ID
	sessionID, err := s.generateSessionID()
	if err != nil {
		// 确保事务回滚
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			fmt.Printf("事务回滚失败: %v\n", rollbackErr)
		}
		// 会话ID生成失败是基础设施问题
		return nil, shareddomain.NewInfrastructureError("会话服务暂时不可用")
	}

	// 创建客户端信息
	clientInfo := &domain.ClientInfo{
		IPAddress: request.ClientIP,
		UserAgent: request.UserAgent,
		DeviceID:  request.DeviceID,
	}

	// 创建会话
	session, err := domain.NewSession(sessionID, userID, jwtToken, "", expiresAt, clientInfo)
	if err != nil {
		// 确保事务回滚
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			fmt.Printf("事务回滚失败: %v\n", rollbackErr)
		}
		// 会话创建失败通常是验证错误
		return nil, shareddomain.NewValidationError(fmt.Sprintf("会话创建失败: %v", err))
	}

	// 保存会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		// 确保事务回滚
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			fmt.Printf("事务回滚失败: %v\n", rollbackErr)
		}
		// 会话保存失败是基础设施问题
		return nil, shareddomain.NewInfrastructureError("会话存储服务暂时不可用")
	}

	// 发布登录事件
	loginEvent := domain.NewUserLoggedInEvent(userID, sessionID, request.ClientIP, request.UserAgent)
	if err := s.eventBus.Publish(ctx, loginEvent); err != nil {
		// 记录错误但不中断流程
		fmt.Printf("发布登录事件失败: %v\n", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		// 提交失败时尝试回滚
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			fmt.Printf("提交失败后回滚也失败: %v\n", rollbackErr)
		}
		return nil, shareddomain.NewInfrastructureError("登录操作提交失败，请重试")
	}

	return &LoginResponse{
		SessionID: sessionID,
		User: &UserDTO{
			ID:       userID,
			Username: username,
			Email:    email,
			Roles:    roles,
			IsActive: authenticatedUser.IsActive,
		},
		ExpiresAt: expiresAt,
	}, nil
}

// checkMandatoryTOTPPolicy 检查强制TOTP策略
func (s *AuthService) checkMandatoryTOTPPolicy(ctx context.Context, userID string, totpEnabled bool) error {
	// 检查用户是否被强制要求启用TOTP
	isEnforced, err := s.totpPolicyService.IsUserTOTPEnforced(ctx, userID)
	if err != nil {
		// 策略检查失败，记录错误但不阻止登录（降级处理）
		fmt.Printf("检查TOTP强制策略失败: %v\n", err)
		return nil
	}

	// 如果用户被强制要求TOTP但未启用，阻止登录
	if isEnforced && !totpEnabled {
		return shareddomain.NewForbiddenError("根据您的角色权限，必须启用双因子认证(TOTP)才能登录系统。请联系管理员或先启用TOTP后再尝试登录")
	}

	return nil
}

// GetUserTOTPPolicyInfo 获取用户TOTP策略信息
func (s *AuthService) GetUserTOTPPolicyInfo(ctx context.Context, userID string) (*UserTOTPPolicyInfo, error) {
	if userID == "" {
		return nil, shareddomain.NewValidationError("用户ID不能为空")
	}

	// 获取用户TOTP策略
	policy, err := s.totpPolicyService.GetUserTOTPPolicy(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("获取用户TOTP策略失败: %w", err)
	}

	// 检查是否必需
	isRequired, err := s.totpPolicyService.IsUserTOTPRequired(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("检查TOTP是否必需失败: %w", err)
	}

	// 检查是否强制
	isEnforced, err := s.totpPolicyService.IsUserTOTPEnforced(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("检查TOTP是否强制失败: %w", err)
	}

	// 获取当前TOTP状态
	totpStatus, err := s.totpAuthService.GetTOTPStatus(ctx, &GetTOTPStatusRequest{UserID: userID})
	var totpEnabled bool
	if err != nil {
		// TOTP状态获取失败，假设未启用
		totpEnabled = false
	} else {
		totpEnabled = totpStatus.Enabled
	}

	return &UserTOTPPolicyInfo{
		UserID:      userID,
		PolicyType:  string(policy),
		IsRequired:  isRequired,
		IsEnforced:  isEnforced,
		TOTPEnabled: totpEnabled,
		Description: s.getTOTPPolicyDescription(policy, isRequired, isEnforced),
		CanLogin:    !isEnforced || totpEnabled, // 如果强制要求TOTP但未启用，则不能登录
	}, nil
}

// ValidateUserTOTPCompliance 验证用户TOTP合规性
func (s *AuthService) ValidateUserTOTPCompliance(ctx context.Context, userID string) error {
	if userID == "" {
		return shareddomain.NewValidationError("用户ID不能为空")
	}

	// 获取当前TOTP状态
	totpStatus, err := s.totpAuthService.GetTOTPStatus(ctx, &GetTOTPStatusRequest{UserID: userID})
	var totpEnabled bool
	if err != nil {
		// TOTP状态获取失败，假设未启用
		totpEnabled = false
	} else {
		totpEnabled = totpStatus.Enabled
	}

	// 验证合规性
	return s.totpPolicyService.ValidateUserTOTPCompliance(ctx, userID, totpEnabled)
}

// getTOTPPolicyDescription 获取TOTP策略描述
func (s *AuthService) getTOTPPolicyDescription(policy rbacApp.TOTPPolicyType, isRequired, isEnforced bool) string {
	switch policy {
	case rbacApp.TOTPPolicyOptional:
		return "双因子认证是可选的，您可以选择启用以提高账户安全性"
	case rbacApp.TOTPPolicyRequired:
		return "根据您的角色，建议启用双因子认证以提高账户安全性"
	case rbacApp.TOTPPolicyEnforced:
		return "根据您的角色，必须启用双因子认证才能登录系统"
	default:
		if isEnforced {
			return "必须启用双因子认证才能登录系统"
		} else if isRequired {
			return "建议启用双因子认证以提高账户安全性"
		}
		return "双因子认证是可选的"
	}
}

// Logout 用户登出
func (s *AuthService) Logout(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return shareddomain.NewValidationError("会话ID不能为空")
	}

	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			err := s.uow.Rollback(ctx)
			if err != nil {
				return
			}
			panic(r)
		}
	}()

	// 查找会话
	session, err := s.sessionRepo.FindBySessionID(ctx, sessionID)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return shareddomain.NewNotFoundError(fmt.Sprintf("会话未找到: %v", err))
	}

	// 将JWT token添加到黑名单
	if err := s.AddTokenToBlacklist(ctx, session.JWTToken(), time.Until(session.ExpiresAt()), "logout"); err != nil {
		fmt.Printf("将令牌添加到黑名单失败: %v\n", err)
		// 不因黑名单添加失败而中断登出流程
	}

	// 使会话失效
	if err := session.Invalidate(); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("使会话失效失败: %w", err)
	}

	// 保存会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("保存会话失败: %w", err)
	}

	// 发布登出事件
	logoutEvent := domain.NewUserLoggedOutEvent(session.UserID(), sessionID, "user_logout")
	if err := s.eventBus.Publish(ctx, logoutEvent); err != nil {
		fmt.Printf("发布登出事件失败: %v\n", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return fmt.Errorf("提交工作单元失败: %w", err)
	}

	return nil
}

// ValidateSession 验证会话
func (s *AuthService) ValidateSession(ctx context.Context, sessionID string) (*SessionInfo, error) {
	if sessionID == "" {
		return nil, shareddomain.NewUnauthorizedError("会话ID不能为空")
	}

	// 查找会话
	session, err := s.sessionRepo.FindBySessionID(ctx, sessionID)
	if err != nil {
		return nil, shareddomain.NewUnauthorizedError("无效的会话")
	}

	// 检查会话是否有效
	if !session.IsValid() {
		return nil, shareddomain.NewUnauthorizedError("会话已过期或无效")
	}

	// 验证JWT令牌
	claims, err := s.jwtService.ValidateToken(session.JWTToken())
	if err != nil {
		return nil, shareddomain.NewUnauthorizedError("无效的JWT令牌")
	}

	// 检查令牌是否在黑名单中
	isBlacklisted, err := s.IsTokenBlacklisted(ctx, session.JWTToken())
	if err != nil {
		return nil, fmt.Errorf("检查令牌黑名单失败: %w", err)
	}
	if isBlacklisted {
		return nil, shareddomain.NewUnauthorizedError("令牌已被列入黑名单")
	}

	return &SessionInfo{
		SessionID: session.SessionID(),
		User: &UserDTO{
			ID:       claims.UserID,
			Username: claims.Username,
			Email:    claims.Email,
			Roles:    claims.Roles,
			IsActive: claims.IsActive,
		},
		JWTToken:  session.JWTToken(),
		ExpiresAt: session.ExpiresAt(),
		Claims:    claims,
	}, nil
}

// RefreshSession 刷新会话
func (s *AuthService) RefreshSession(ctx context.Context, sessionID string) (*SessionInfo, error) {
	if sessionID == "" {
		return nil, shareddomain.NewValidationError("会话ID不能为空")
	}

	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return nil, fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			err := s.uow.Rollback(ctx)
			if err != nil {
				return
			}
			panic(r)
		}
	}()

	// 查找会话
	session, err := s.sessionRepo.FindBySessionID(ctx, sessionID)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewUnauthorizedError("无效的会话")
	}

	// 验证当前JWT令牌
	claims, err := s.jwtService.ValidateToken(session.JWTToken())
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewUnauthorizedError("无效的JWT令牌")
	}

	// 生成新的JWT令牌（保持原有的双因子认证状态）
	newExpiresAt := time.Now().Add(24 * time.Hour)
	newJWTToken, err := s.jwtService.GenerateTokenWithTwoFactor(
		claims.UserID,
		claims.Username,
		claims.Email,
		claims.Roles,
		claims.Permissions,
		claims.IsActive,
		claims.TwoFactorCompleted,
		claims.TOTPEnabled,
		newExpiresAt,
	)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("生成新的JWT令牌失败: %w", err)
	}

	// 刷新会话
	if err := session.RefreshJWTToken(newJWTToken, newExpiresAt); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("刷新会话失败: %w", err)
	}

	// 保存会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("保存会话失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	return &SessionInfo{
		SessionID: session.SessionID(),
		User: &UserDTO{
			ID:       claims.UserID,
			Username: claims.Username,
			Email:    claims.Email,
			Roles:    claims.Roles,
			IsActive: claims.IsActive,
		},
		JWTToken:  session.JWTToken(),
		ExpiresAt: session.ExpiresAt(),
	}, nil
}

// AddTokenToBlacklist 将JWT token添加到黑名单
func (s *AuthService) AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration, reason string) error {
	// 创建AuthToken值对象来获取哈希
	authToken, err := domain.NewJWTToken(tokenString, time.Now().Add(expiration))
	if err != nil {
		return fmt.Errorf("创建AuthToken失败: %w", err)
	}

	// 添加到黑名单
	return s.tokenBlacklistRepo.AddToBlacklist(ctx, authToken.Hash(), time.Now().Add(expiration), reason)
}

// IsTokenBlacklisted 检查JWT token是否在黑名单中
func (s *AuthService) IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error) {
	// 创建AuthToken值对象来获取哈希
	authToken, err := domain.NewJWTToken(tokenString, time.Now().Add(time.Hour))
	if err != nil {
		return false, fmt.Errorf("创建AuthToken失败: %w", err)
	}

	return s.tokenBlacklistRepo.IsBlacklisted(ctx, authToken.Hash())
}

// GetUserSessions 获取用户的所有会话
func (s *AuthService) GetUserSessions(ctx context.Context, userID string) ([]*SessionDTO, error) {
	sessions, err := s.sessionRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("查找用户会话失败: %w", err)
	}

	sessionDTOs := make([]*SessionDTO, len(sessions))
	for i, session := range sessions {
		sessionDTOs[i] = &SessionDTO{
			SessionID: session.SessionID(),
			ClientInfo: ClientInfo{
				IPAddress: session.ClientInfo().IPAddress,
				UserAgent: session.ClientInfo().UserAgent,
				DeviceID:  session.ClientInfo().DeviceID,
			},
			ExpiresAt: session.ExpiresAt(),
			IsActive:  session.IsActive(),
			CreatedAt: session.CreatedAt(),
		}
	}

	return sessionDTOs, nil
}

// InvalidateUserSessions 使用户的所有会话失效
func (s *AuthService) InvalidateUserSessions(ctx context.Context, userID string) error {
	return s.sessionRepo.InvalidateSessionsByUserID(ctx, userID)
}

// CleanupExpiredSessions 清理过期会话
func (s *AuthService) CleanupExpiredSessions(ctx context.Context) error {
	return s.sessionRepo.DeleteExpiredSessions(ctx)
}

// CleanupExpiredBlacklistEntries 清理过期的黑名单条目
func (s *AuthService) CleanupExpiredBlacklistEntries(ctx context.Context) error {
	return s.tokenBlacklistRepo.CleanupExpiredEntries(ctx)
}

// 私有方法

// handleAuthenticationError 处理认证错误，确保返回适当的错误类型
func (s *AuthService) handleAuthenticationError(err error) error {
	// 如果已经是适当的领域错误，直接返回
	if shareddomain.IsUnauthorizedError(err) ||
		shareddomain.IsValidationError(err) {
		return err
	}

	// 检查是否是基础设施错误（通过类型断言）
	var infrastructureErrorType *shareddomain.InfrastructureErrorType
	if errors.As(err, &infrastructureErrorType) {
		return err
	}

	// 对于其他类型的错误，返回通用的认证失败错误
	return shareddomain.NewUnauthorizedError("认证失败")
}

// generateSessionID 生成会话ID
func (s *AuthService) generateSessionID() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// createTwoFactorSession 创建双因子认证会话
func (s *AuthService) createTwoFactorSession(ctx context.Context, userID, username, email string, roles, permissions []string, isActive bool, request *LoginRequest) (*LoginResponse, error) {
	// 生成会话ID
	sessionID, err := s.generateSessionID()
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewInfrastructureError("会话服务暂时不可用")
	}

	// 创建客户端信息
	clientInfo := &domain.ClientInfo{
		IPAddress: request.ClientIP,
		UserAgent: request.UserAgent,
		DeviceID:  request.DeviceID,
	}

	// 创建双因子认证会话（15分钟过期）
	twoFactorSession, err := domain.NewTwoFactorSession(
		sessionID,
		userID,
		username,
		email,
		roles,
		permissions,
		isActive,
		clientInfo,
		true, // TOTP required
		15*time.Minute,
	)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewValidationError(fmt.Sprintf("双因子认证会话创建失败: %v", err))
	}

	// 保存双因子认证会话
	if err := s.twoFactorSessionRepo.Save(ctx, twoFactorSession); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewInfrastructureError("双因子认证会话存储服务暂时不可用")
	}

	// 发布领域事件
	for _, event := range twoFactorSession.DomainEvents() {
		if err := s.eventBus.Publish(ctx, event); err != nil {
			fmt.Printf("发布领域事件失败: %v\n", err)
		}
	}
	twoFactorSession.ClearDomainEvents()

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, shareddomain.NewInfrastructureError("登录操作提交失败，请重试")
	}

	// 返回需要双因子认证的响应
	return &LoginResponse{
		SessionID: sessionID,
		User: &UserDTO{
			ID:       userID,
			Username: username,
			Email:    email,
			Roles:    roles,
			IsActive: isActive,
		},
		ExpiresAt:          twoFactorSession.ExpiresAt(),
		RequiresTwoFactor:  true,
		TwoFactorSessionID: sessionID,
	}, nil
}

// CompleteTwoFactorAuth 完成双因子认证
func (s *AuthService) CompleteTwoFactorAuth(ctx context.Context, request *TwoFactorLoginRequest) (*LoginResponse, error) {
	// 验证请求
	if err := request.Validate(); err != nil {
		return nil, shareddomain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return nil, fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			err := s.uow.Rollback(ctx)
			if err != nil {
				return
			}
			panic(r)
		}
	}()

	// 查找双因子认证会话
	twoFactorSession, err := s.twoFactorSessionRepo.FindBySessionID(ctx, request.SessionID)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewNotFoundError("双因子认证会话未找到")
	}

	// 检查会话是否有效
	if !twoFactorSession.IsValid() {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewUnauthorizedError("双因子认证会话已过期或无效")
	}

	// 验证TOTP或恢复代码
	var validationErr error
	if request.CodeType == "totp" {
		_, validationErr = s.totpAuthService.ValidateTOTPCode(ctx, &ValidateTOTPCodeRequest{
			UserID: twoFactorSession.UserID(),
			Code:   request.Code,
		})
	} else if request.CodeType == "recovery" {
		_, validationErr = s.totpAuthService.ValidateRecoveryCode(ctx, &ValidateRecoveryCodeRequest{
			UserID: twoFactorSession.UserID(),
			Code:   request.Code,
		})
	} else {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewValidationError("无效的验证码类型")
	}

	if validationErr != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("验证码验证失败: %w", validationErr)
	}

	// 完成TOTP验证
	if err := twoFactorSession.CompleteTOTPVerification(); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("完成TOTP验证失败: %w", err)
	}

	// 保存双因子认证会话
	if err := s.twoFactorSessionRepo.Save(ctx, twoFactorSession); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("保存双因子认证会话失败: %w", err)
	}

	// 生成最终的JWT令牌（包含双因子认证完成标记）
	expiresAt := time.Now().Add(24 * time.Hour)
	jwtToken, err := s.jwtService.GenerateTokenWithTwoFactor(
		twoFactorSession.UserID(),
		twoFactorSession.Username(),
		twoFactorSession.Email(),
		twoFactorSession.Roles(),
		twoFactorSession.Permissions(),
		twoFactorSession.IsActive(),
		true, // two factor completed
		true, // TOTP enabled
		expiresAt,
	)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewInfrastructureError("令牌生成服务暂时不可用")
	}

	// 生成最终会话ID
	finalSessionID, err := s.generateSessionID()
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewInfrastructureError("会话服务暂时不可用")
	}

	// 创建最终会话
	session, err := domain.NewSession(finalSessionID, twoFactorSession.UserID(), jwtToken, "", expiresAt, twoFactorSession.ClientInfo())
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewValidationError(fmt.Sprintf("会话创建失败: %v", err))
	}

	// 保存最终会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewInfrastructureError("会话存储服务暂时不可用")
	}

	// 发布登录完成事件
	loginEvent := domain.NewUserLoggedInEvent(twoFactorSession.UserID(), finalSessionID, twoFactorSession.ClientInfo().IPAddress, twoFactorSession.ClientInfo().UserAgent)
	if err := s.eventBus.Publish(ctx, loginEvent); err != nil {
		fmt.Printf("发布登录事件失败: %v\n", err)
	}

	// 发布双因子认证会话的领域事件
	for _, event := range twoFactorSession.DomainEvents() {
		if err := s.eventBus.Publish(ctx, event); err != nil {
			fmt.Printf("发布领域事件失败: %v\n", err)
		}
	}
	twoFactorSession.ClearDomainEvents()

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, shareddomain.NewInfrastructureError("双因子认证完成操作提交失败，请重试")
	}

	return &LoginResponse{
		SessionID: finalSessionID,
		User: &UserDTO{
			ID:       twoFactorSession.UserID(),
			Username: twoFactorSession.Username(),
			Email:    twoFactorSession.Email(),
			Roles:    twoFactorSession.Roles(),
			IsActive: twoFactorSession.IsActive(),
		},
		ExpiresAt:         expiresAt,
		RequiresTwoFactor: false,
	}, nil
}
