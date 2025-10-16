package application

import (
	"context"
	"fmt"

	"moeserver/internal/contexts/auth/domain"
	rbacApp "moeserver/internal/contexts/rbac/application"
	shareddomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/persistence"
	"moeserver/shared/infrastructure/totp"
)

// TOTPAuthService TOTP认证服务
type TOTPAuthService struct {
	totpService          totp.TOTPService
	twoFactorSessionRepo domain.TwoFactorSessionRepository
	uow                  persistence.UnitOfWork
	eventBus             events.EventBus
	rbacACL              RBACPermissionService
	totpPolicyService    rbacApp.TOTPPolicyService
}

// NewTOTPAuthService 创建TOTP认证服务
func NewTOTPAuthService(
	totpService totp.TOTPService,
	twoFactorSessionRepo domain.TwoFactorSessionRepository,
	uow persistence.UnitOfWork,
	eventBus events.EventBus,
	rbacACL RBACPermissionService,
	totpPolicyService rbacApp.TOTPPolicyService,
) *TOTPAuthService {
	return &TOTPAuthService{
		totpService:          totpService,
		twoFactorSessionRepo: twoFactorSessionRepo,
		uow:                  uow,
		eventBus:             eventBus,
		rbacACL:              rbacACL,
		totpPolicyService:    totpPolicyService,
	}
}

// SetupTOTP 设置TOTP
func (s *TOTPAuthService) SetupTOTP(ctx context.Context, request *SetupTOTPRequest) (*SetupTOTPResponse, error) {
	// 验证请求
	if err := request.Validate(); err != nil {
		return nil, shareddomain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 检查权限
	permissionResult, err := s.rbacACL.ValidateUserPermission(ctx, request.UserID, "totp:enable")
	if err != nil {
		return nil, shareddomain.NewInfrastructureError("权限检查失败")
	}
	if !permissionResult.HasPermission {
		return nil, shareddomain.NewForbiddenError("没有启用TOTP的权限")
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

	// 生成TOTP密钥
	secret, err := s.totpService.GenerateSecret(ctx, request.UserID)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("生成TOTP密钥失败: %w", err)
	}

	// 生成二维码
	qrCode, err := s.totpService.GenerateQRCode(secret.Secret, secret.Issuer, secret.Account)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("生成二维码失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	return &SetupTOTPResponse{
		Secret:    secret.Secret,
		QRCodeURL: secret.QRCodeURL,
		QRCode:    qrCode,
		Issuer:    secret.Issuer,
		Account:   secret.Account,
	}, nil
}

// VerifyTOTPSetup 验证TOTP设置
func (s *TOTPAuthService) VerifyTOTPSetup(ctx context.Context, request *VerifyTOTPSetupRequest) error {
	// 验证请求
	if err := request.Validate(); err != nil {
		return shareddomain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 检查权限
	permissionResult, err := s.rbacACL.ValidateUserPermission(ctx, request.UserID, "totp:enable")
	if err != nil {
		return shareddomain.NewInfrastructureError("权限检查失败")
	}
	if !permissionResult.HasPermission {
		return shareddomain.NewForbiddenError("没有启用TOTP的权限")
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

	// 启用TOTP
	if err := s.totpService.EnableTOTP(ctx, request.UserID, request.Secret, request.Code); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("启用TOTP失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return fmt.Errorf("提交工作单元失败: %w", err)
	}

	return nil
}

// DisableTOTP 禁用TOTP
func (s *TOTPAuthService) DisableTOTP(ctx context.Context, request *DisableTOTPRequest) error {
	// 验证请求
	if err := request.Validate(); err != nil {
		return shareddomain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 检查权限
	permissionResult, err := s.rbacACL.ValidateUserPermission(ctx, request.UserID, "totp:disable")
	if err != nil {
		return shareddomain.NewInfrastructureError("权限检查失败")
	}
	if !permissionResult.HasPermission {
		return shareddomain.NewForbiddenError("没有禁用TOTP的权限")
	}

	// 检查TOTP策略是否允许禁用
	if err := s.checkTOTPDisablePolicy(ctx, request.UserID); err != nil {
		return err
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

	// 禁用TOTP
	if err := s.totpService.DisableTOTP(ctx, request.UserID); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("禁用TOTP失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return fmt.Errorf("提交工作单元失败: %w", err)
	}

	return nil
}

// ValidateTOTPCode 验证TOTP代码
func (s *TOTPAuthService) ValidateTOTPCode(ctx context.Context, request *ValidateTOTPCodeRequest) (*ValidateTOTPCodeResponse, error) {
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

	// 验证TOTP代码
	result, err := s.totpService.ValidateCode(ctx, request.UserID, request.Code)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("验证TOTP代码失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	return &ValidateTOTPCodeResponse{
		Valid:     result.Valid,
		UserID:    result.UserID,
		Timestamp: result.Timestamp,
	}, nil
}

// ValidateRecoveryCode 验证恢复代码
func (s *TOTPAuthService) ValidateRecoveryCode(ctx context.Context, request *ValidateRecoveryCodeRequest) (*ValidateRecoveryCodeResponse, error) {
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

	// 验证恢复代码
	err := s.totpService.ValidateRecoveryCode(ctx, request.UserID, request.Code)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return &ValidateRecoveryCodeResponse{
			Valid:  false,
			UserID: request.UserID,
		}, err
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	return &ValidateRecoveryCodeResponse{
		Valid:  true,
		UserID: request.UserID,
	}, nil
}

// GenerateRecoveryCodes 生成恢复代码
func (s *TOTPAuthService) GenerateRecoveryCodes(ctx context.Context, request *GenerateRecoveryCodesRequest) (*GenerateRecoveryCodesResponse, error) {
	// 验证请求
	if err := request.Validate(); err != nil {
		return nil, shareddomain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 检查权限
	permissionResult, err := s.rbacACL.ValidateUserPermission(ctx, request.UserID, "totp:manage")
	if err != nil {
		return nil, shareddomain.NewInfrastructureError("权限检查失败")
	}
	if !permissionResult.HasPermission {
		return nil, shareddomain.NewForbiddenError("没有管理TOTP的权限")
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

	// 生成恢复代码
	codes, err := s.totpService.GenerateRecoveryCodes(ctx, request.UserID)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("生成恢复代码失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	return &GenerateRecoveryCodesResponse{
		Codes:  codes,
		UserID: request.UserID,
	}, nil
}

// GetTOTPStatus 获取TOTP状态
func (s *TOTPAuthService) GetTOTPStatus(ctx context.Context, request *GetTOTPStatusRequest) (*GetTOTPStatusResponse, error) {
	// 验证请求
	if err := request.Validate(); err != nil {
		return nil, shareddomain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 检查权限
	permissionResult, err := s.rbacACL.ValidateUserPermission(ctx, request.UserID, "totp:view_status")
	if err != nil {
		return nil, shareddomain.NewInfrastructureError("权限检查失败")
	}
	if !permissionResult.HasPermission {
		return nil, shareddomain.NewForbiddenError("没有查看TOTP状态的权限")
	}

	// 获取TOTP状态
	status, err := s.totpService.GetTOTPStatus(ctx, request.UserID)
	if err != nil {
		return nil, fmt.Errorf("获取TOTP状态失败: %w", err)
	}

	return &GetTOTPStatusResponse{
		UserID:           status.UserID,
		Enabled:          status.Enabled,
		BackupCodesCount: status.BackupCodesCount,
		LastUsedAt:       status.LastUsedAt,
		CreatedAt:        status.CreatedAt,
		UpdatedAt:        status.UpdatedAt,
	}, nil
}

// CompleteTwoFactorSession 完成双因子认证会话
func (s *TOTPAuthService) CompleteTwoFactorSession(ctx context.Context, sessionID string) (*domain.TwoFactorSession, error) {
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

	// 查找双因子认证会话
	session, err := s.twoFactorSessionRepo.FindBySessionID(ctx, sessionID)
	if err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, shareddomain.NewNotFoundError("双因子认证会话未找到")
	}

	// 完成TOTP验证
	if err := session.CompleteTOTPVerification(); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("完成TOTP验证失败: %w", err)
	}

	// 保存会话
	if err := s.twoFactorSessionRepo.Save(ctx, session); err != nil {
		err := s.uow.Rollback(ctx)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("保存双因子认证会话失败: %w", err)
	}

	// 发布领域事件
	for _, event := range session.DomainEvents() {
		if err := s.eventBus.Publish(ctx, event); err != nil {
			fmt.Printf("发布领域事件失败: %v\n", err)
		}
	}
	session.ClearDomainEvents()

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	return session, nil
}

// CleanupExpiredTwoFactorSessions 清理过期的双因子认证会话
func (s *TOTPAuthService) CleanupExpiredTwoFactorSessions(ctx context.Context) error {
	return s.twoFactorSessionRepo.CleanupExpiredSessions(ctx)
}

// checkTOTPDisablePolicy 检查TOTP禁用策略
func (s *TOTPAuthService) checkTOTPDisablePolicy(ctx context.Context, userID string) error {
	// 检查用户是否被强制要求启用TOTP
	isEnforced, err := s.totpPolicyService.IsUserTOTPEnforced(ctx, userID)
	if err != nil {
		// 策略检查失败，记录错误但允许禁用（降级处理）
		fmt.Printf("检查TOTP强制策略失败: %v\n", err)
		return nil
	}

	// 如果用户被强制要求TOTP，不允许禁用
	if isEnforced {
		return shareddomain.NewForbiddenError("根据您的角色权限，不允许禁用双因子认证(TOTP)。如需禁用，请联系管理员")
	}

	return nil
}

// GetUserTOTPPolicyInfo 获取用户TOTP策略信息
func (s *TOTPAuthService) GetUserTOTPPolicyInfo(ctx context.Context, userID string) (*UserTOTPPolicyInfo, error) {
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
	totpStatus, err := s.GetTOTPStatus(ctx, &GetTOTPStatusRequest{UserID: userID})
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

// getTOTPPolicyDescription 获取TOTP策略描述
func (s *TOTPAuthService) getTOTPPolicyDescription(policy rbacApp.TOTPPolicyType, isRequired, isEnforced bool) string {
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

// GetTOTPService 获取TOTP服务（用于安全和监控功能）
func (s *TOTPAuthService) GetTOTPService() totp.TOTPService {
	return s.totpService
}
