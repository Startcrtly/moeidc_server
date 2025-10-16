package infrastructure

import (
	"context"
	"fmt"

	"moeserver/internal/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
)

// TOTPPermissionDefinition TOTP权限定义
type TOTPPermissionDefinition struct {
	Code        string
	Name        string
	Description string
	Resource    domain.ResourceType
	Action      domain.ActionType
}

// GetTOTPPermissions 获取所有TOTP相关权限定义
func GetTOTPPermissions() []TOTPPermissionDefinition {
	return []TOTPPermissionDefinition{
		{
			Code:        "totp:enable",
			Name:        "启用双因子认证",
			Description: "允许用户为自己的账户启用TOTP双因子认证",
			Resource:    domain.ResourceTypeTOTP,
			Action:      domain.ActionTypeEnable,
		},
		{
			Code:        "totp:disable",
			Name:        "禁用双因子认证",
			Description: "允许用户为自己的账户禁用TOTP双因子认证",
			Resource:    domain.ResourceTypeTOTP,
			Action:      domain.ActionTypeDisable,
		},
		{
			Code:        "totp:manage_others",
			Name:        "管理他人双因子认证",
			Description: "允许管理员管理其他用户的TOTP双因子认证设置",
			Resource:    domain.ResourceTypeTOTP,
			Action:      domain.ActionTypeManage,
		},
		{
			Code:        "totp:view_status",
			Name:        "查看双因子认证状态",
			Description: "允许查看用户的TOTP双因子认证启用状态",
			Resource:    domain.ResourceTypeTOTP,
			Action:      domain.ActionTypeView,
		},
	}
}

// TOTPPermissionInitializer TOTP权限初始化器
type TOTPPermissionInitializer struct {
	rbacRepo domain.RBACRepository
}

// NewTOTPPermissionInitializer 创建TOTP权限初始化器
func NewTOTPPermissionInitializer(rbacRepo domain.RBACRepository) *TOTPPermissionInitializer {
	return &TOTPPermissionInitializer{
		rbacRepo: rbacRepo,
	}
}

// InitializeTOTPPermissions 初始化TOTP权限
func (t *TOTPPermissionInitializer) InitializeTOTPPermissions(ctx context.Context) error {
	permissions := GetTOTPPermissions()

	for _, permDef := range permissions {
		// 检查权限是否已存在
		permissionCode, err := domain.NewPermissionCode(permDef.Code)
		if err != nil {
			return fmt.Errorf("invalid permission code %s: %w", permDef.Code, err)
		}

		existingPermission, err := t.rbacRepo.FindPermissionByCode(ctx, permissionCode)
		if err != nil && !sharedDomain.IsNotFoundError(err) {
			return fmt.Errorf("failed to check permission existence for %s: %w", permDef.Code, err)
		}

		// 如果权限已存在，跳过
		if existingPermission != nil {
			continue
		}

		// 创建新权限
		permission, err := domain.NewPermission(
			permDef.Code,
			permDef.Name,
			permDef.Description,
			permDef.Resource,
			permDef.Action,
		)
		if err != nil {
			return fmt.Errorf("failed to create permission %s: %w", permDef.Code, err)
		}

		// 保存权限
		if err := t.rbacRepo.SavePermission(ctx, permission); err != nil {
			return fmt.Errorf("failed to save permission %s: %w", permDef.Code, err)
		}
	}

	return nil
}

// GetTOTPPermissionCodes 获取所有TOTP权限代码
func GetTOTPPermissionCodes() []string {
	return domain.GetTOTPPermissionCodes()
}

// IsTOTPPermission 检查权限代码是否为TOTP相关权限
func IsTOTPPermission(code string) bool {
	return domain.IsTOTPPermission(code)
}
