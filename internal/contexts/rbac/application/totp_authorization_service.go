package application

import (
	"context"
	"fmt"

	"moeserver/internal/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
)

// TOTPAuthorizationService TOTP授权服务接口
type TOTPAuthorizationService interface {
	// 检查用户是否可以启用TOTP
	CanEnableTOTP(ctx context.Context, userID string) (bool, error)

	// 检查用户是否可以禁用TOTP
	CanDisableTOTP(ctx context.Context, userID string) (bool, error)

	// 检查用户是否可以管理其他用户的TOTP
	CanManageOthersTOTP(ctx context.Context, userID string) (bool, error)

	// 检查用户是否可以查看TOTP状态
	CanViewTOTPStatus(ctx context.Context, userID, targetUserID string) (bool, error)

	// 检查用户是否有指定的TOTP权限
	HasTOTPPermission(ctx context.Context, userID, permissionCode string) (bool, error)

	// 获取用户的所有TOTP权限
	GetUserTOTPPermissions(ctx context.Context, userID string) ([]string, error)
}

// TOTPAuthorizationServiceImpl TOTP授权服务实现
type TOTPAuthorizationServiceImpl struct {
	authzService AuthorizationService
	rbacRepo     domain.RBACRepository
}

// NewTOTPAuthorizationService 创建TOTP授权服务实例
func NewTOTPAuthorizationService(authzService AuthorizationService, rbacRepo domain.RBACRepository) TOTPAuthorizationService {
	return &TOTPAuthorizationServiceImpl{
		authzService: authzService,
		rbacRepo:     rbacRepo,
	}
}

// CanEnableTOTP 检查用户是否可以启用TOTP
func (s *TOTPAuthorizationServiceImpl) CanEnableTOTP(ctx context.Context, userID string) (bool, error) {
	return s.HasTOTPPermission(ctx, userID, "totp:enable")
}

// CanDisableTOTP 检查用户是否可以禁用TOTP
func (s *TOTPAuthorizationServiceImpl) CanDisableTOTP(ctx context.Context, userID string) (bool, error) {
	return s.HasTOTPPermission(ctx, userID, "totp:disable")
}

// CanManageOthersTOTP 检查用户是否可以管理其他用户的TOTP
func (s *TOTPAuthorizationServiceImpl) CanManageOthersTOTP(ctx context.Context, userID string) (bool, error) {
	return s.HasTOTPPermission(ctx, userID, "totp:manage_others")
}

// CanViewTOTPStatus 检查用户是否可以查看TOTP状态
func (s *TOTPAuthorizationServiceImpl) CanViewTOTPStatus(ctx context.Context, userID, targetUserID string) (bool, error) {
	// 用户总是可以查看自己的TOTP状态
	if userID == targetUserID {
		return true, nil
	}

	// 检查是否有查看权限或管理权限
	hasViewPermission, err := s.HasTOTPPermission(ctx, userID, "totp:view_status")
	if err != nil {
		return false, err
	}

	if hasViewPermission {
		return true, nil
	}

	// 检查是否有管理权限
	return s.HasTOTPPermission(ctx, userID, "totp:manage_others")
}

// HasTOTPPermission 检查用户是否有指定的TOTP权限
func (s *TOTPAuthorizationServiceImpl) HasTOTPPermission(ctx context.Context, userID, permissionCode string) (bool, error) {
	// 验证是否为TOTP权限
	if !domain.IsTOTPPermission(permissionCode) {
		return false, sharedDomain.NewValidationError("invalid TOTP permission code")
	}

	// 使用现有的授权服务检查权限
	return s.authzService.HasPermission(ctx, userID, permissionCode)
}

// GetUserTOTPPermissions 获取用户的所有TOTP权限
func (s *TOTPAuthorizationServiceImpl) GetUserTOTPPermissions(ctx context.Context, userID string) ([]string, error) {
	// 获取用户的所有权限
	userPermissions, err := s.authzService.GetUserPermissions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user permissions: %w", err)
	}

	// 过滤出TOTP相关权限
	totpPermissions := make([]string, 0)
	totpCodes := domain.GetTOTPPermissionCodes()

	for _, userPerm := range userPermissions {
		for _, totpCode := range totpCodes {
			if userPerm == totpCode {
				totpPermissions = append(totpPermissions, userPerm)
				break
			}
		}
	}

	return totpPermissions, nil
}

// TOTPPermissionChecker TOTP权限检查器（用于中间件）
type TOTPPermissionChecker struct {
	totpAuthzService TOTPAuthorizationService
}

// NewTOTPPermissionChecker 创建TOTP权限检查器
func NewTOTPPermissionChecker(totpAuthzService TOTPAuthorizationService) *TOTPPermissionChecker {
	return &TOTPPermissionChecker{
		totpAuthzService: totpAuthzService,
	}
}

// CheckTOTPPermission 检查TOTP权限（用于中间件）
func (c *TOTPPermissionChecker) CheckTOTPPermission(ctx context.Context, userID, permissionCode string) error {
	hasPermission, err := c.totpAuthzService.HasTOTPPermission(ctx, userID, permissionCode)
	if err != nil {
		return fmt.Errorf("failed to check TOTP permission: %w", err)
	}

	if !hasPermission {
		return sharedDomain.NewForbiddenError("insufficient TOTP permissions")
	}

	return nil
}

// CheckCanManageUserTOTP 检查是否可以管理指定用户的TOTP
func (c *TOTPPermissionChecker) CheckCanManageUserTOTP(ctx context.Context, userID, targetUserID string) error {
	// 用户可以管理自己的TOTP（如果有启用/禁用权限）
	if userID == targetUserID {
		canEnable, err := c.totpAuthzService.CanEnableTOTP(ctx, userID)
		if err != nil {
			return fmt.Errorf("failed to check enable permission: %w", err)
		}

		canDisable, err := c.totpAuthzService.CanDisableTOTP(ctx, userID)
		if err != nil {
			return fmt.Errorf("failed to check disable permission: %w", err)
		}

		if canEnable || canDisable {
			return nil
		}

		return sharedDomain.NewForbiddenError("no permission to manage own TOTP")
	}

	// 管理其他用户需要管理权限
	canManageOthers, err := c.totpAuthzService.CanManageOthersTOTP(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to check manage others permission: %w", err)
	}

	if !canManageOthers {
		return sharedDomain.NewForbiddenError("no permission to manage other users' TOTP")
	}

	return nil
}
