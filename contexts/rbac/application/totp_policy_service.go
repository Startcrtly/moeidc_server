package application

import (
	"context"
	"fmt"
	"strings"

	"moeserver/contexts/rbac/domain"
	sharedDomain "moeserver/shared/domain"
)

// TOTPPolicyType TOTP策略类型
type TOTPPolicyType string

const (
	// TOTPPolicyOptional TOTP可选
	TOTPPolicyOptional TOTPPolicyType = "optional"
	// TOTPPolicyRequired TOTP必需
	TOTPPolicyRequired TOTPPolicyType = "required"
	// TOTPPolicyEnforced TOTP强制（阻止登录）
	TOTPPolicyEnforced TOTPPolicyType = "enforced"
)

// TOTPPolicyRule TOTP策略规则
type TOTPPolicyRule struct {
	RoleName    string         `json:"role_name"`
	PolicyType  TOTPPolicyType `json:"policy_type"`
	Description string         `json:"description"`
}

// TOTPPolicyConfig TOTP策略配置
type TOTPPolicyConfig struct {
	DefaultPolicy TOTPPolicyType    `json:"default_policy"`
	RolePolicies  []*TOTPPolicyRule `json:"role_policies"`
}

// TOTPPolicyService TOTP策略服务接口
type TOTPPolicyService interface {
	// 获取用户的TOTP策略
	GetUserTOTPPolicy(ctx context.Context, userID string) (TOTPPolicyType, error)
	
	// 检查用户是否需要启用TOTP
	IsUserTOTPRequired(ctx context.Context, userID string) (bool, error)
	
	// 检查用户是否被强制要求TOTP
	IsUserTOTPEnforced(ctx context.Context, userID string) (bool, error)
	
	// 验证用户TOTP状态是否符合策略要求
	ValidateUserTOTPCompliance(ctx context.Context, userID string, totpEnabled bool) error
	
	// 获取角色的TOTP策略
	GetRoleTOTPPolicy(ctx context.Context, roleName string) (TOTPPolicyType, error)
	
	// 更新角色的TOTP策略
	UpdateRoleTOTPPolicy(ctx context.Context, roleName string, policyType TOTPPolicyType) error
	
	// 获取所有TOTP策略配置
	GetTOTPPolicyConfig(ctx context.Context) (*TOTPPolicyConfig, error)
}

// TOTPPolicyServiceImpl TOTP策略服务实现
type TOTPPolicyServiceImpl struct {
	rbacRepo    domain.RBACRepository
	roleService *RoleServiceImpl
	config      *TOTPPolicyConfig
}

// NewTOTPPolicyService 创建TOTP策略服务实例
func NewTOTPPolicyService(rbacRepo domain.RBACRepository, roleService *RoleServiceImpl) TOTPPolicyService {
	// 默认策略配置
	defaultConfig := &TOTPPolicyConfig{
		DefaultPolicy: TOTPPolicyOptional,
		RolePolicies: []*TOTPPolicyRule{
			{
				RoleName:    "Admin",
				PolicyType:  TOTPPolicyEnforced,
				Description: "管理员必须启用双因子认证",
			},
			{
				RoleName:    "SuperAdmin",
				PolicyType:  TOTPPolicyEnforced,
				Description: "超级管理员必须启用双因子认证",
			},
			{
				RoleName:    "Moderator",
				PolicyType:  TOTPPolicyRequired,
				Description: "版主建议启用双因子认证",
			},
		},
	}

	return &TOTPPolicyServiceImpl{
		rbacRepo:    rbacRepo,
		roleService: roleService,
		config:      defaultConfig,
	}
}

// GetUserTOTPPolicy 获取用户的TOTP策略
func (s *TOTPPolicyServiceImpl) GetUserTOTPPolicy(ctx context.Context, userID string) (TOTPPolicyType, error) {
	// 获取用户角色
	userRoles, err := s.roleService.GetUserRoles(ctx, userID)
	if err != nil {
		return TOTPPolicyOptional, fmt.Errorf("failed to get user roles: %w", err)
	}

	// 如果用户没有角色，返回默认策略
	if len(userRoles) == 0 {
		return s.config.DefaultPolicy, nil
	}

	// 查找最严格的策略
	strictestPolicy := s.config.DefaultPolicy
	
	for _, userRole := range userRoles {
		rolePolicy := s.getRolePolicyFromConfig(userRole.Name)
		if s.isPolicyStricter(rolePolicy, strictestPolicy) {
			strictestPolicy = rolePolicy
		}
	}

	return strictestPolicy, nil
}

// IsUserTOTPRequired 检查用户是否需要启用TOTP
func (s *TOTPPolicyServiceImpl) IsUserTOTPRequired(ctx context.Context, userID string) (bool, error) {
	policy, err := s.GetUserTOTPPolicy(ctx, userID)
	if err != nil {
		return false, err
	}

	return policy == TOTPPolicyRequired || policy == TOTPPolicyEnforced, nil
}

// IsUserTOTPEnforced 检查用户是否被强制要求TOTP
func (s *TOTPPolicyServiceImpl) IsUserTOTPEnforced(ctx context.Context, userID string) (bool, error) {
	policy, err := s.GetUserTOTPPolicy(ctx, userID)
	if err != nil {
		return false, err
	}

	return policy == TOTPPolicyEnforced, nil
}

// ValidateUserTOTPCompliance 验证用户TOTP状态是否符合策略要求
func (s *TOTPPolicyServiceImpl) ValidateUserTOTPCompliance(ctx context.Context, userID string, totpEnabled bool) error {
	policy, err := s.GetUserTOTPPolicy(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get user TOTP policy: %w", err)
	}

	switch policy {
	case TOTPPolicyOptional:
		// 可选策略，无需验证
		return nil
		
	case TOTPPolicyRequired:
		// 必需策略，建议启用但不强制
		if !totpEnabled {
			return sharedDomain.NewBusinessRuleError("TOTP is required for your role but not enforced")
		}
		return nil
		
	case TOTPPolicyEnforced:
		// 强制策略，必须启用
		if !totpEnabled {
			return sharedDomain.NewForbiddenError("TOTP is mandatory for your role and must be enabled before login")
		}
		return nil
		
	default:
		return sharedDomain.NewValidationError("unknown TOTP policy type")
	}
}

// GetRoleTOTPPolicy 获取角色的TOTP策略
func (s *TOTPPolicyServiceImpl) GetRoleTOTPPolicy(ctx context.Context, roleName string) (TOTPPolicyType, error) {
	if roleName == "" {
		return TOTPPolicyOptional, sharedDomain.NewValidationError("role name cannot be empty")
	}

	return s.getRolePolicyFromConfig(roleName), nil
}

// UpdateRoleTOTPPolicy 更新角色的TOTP策略
func (s *TOTPPolicyServiceImpl) UpdateRoleTOTPPolicy(ctx context.Context, roleName string, policyType TOTPPolicyType) error {
	if roleName == "" {
		return sharedDomain.NewValidationError("role name cannot be empty")
	}

	if !s.isValidPolicyType(policyType) {
		return sharedDomain.NewValidationError("invalid TOTP policy type")
	}

	// 查找现有策略规则
	for i, rule := range s.config.RolePolicies {
		if strings.EqualFold(rule.RoleName, roleName) {
			// 更新现有规则
			s.config.RolePolicies[i].PolicyType = policyType
			return nil
		}
	}

	// 添加新规则
	newRule := &TOTPPolicyRule{
		RoleName:    roleName,
		PolicyType:  policyType,
		Description: fmt.Sprintf("TOTP policy for %s role", roleName),
	}
	s.config.RolePolicies = append(s.config.RolePolicies, newRule)

	return nil
}

// GetTOTPPolicyConfig 获取所有TOTP策略配置
func (s *TOTPPolicyServiceImpl) GetTOTPPolicyConfig(ctx context.Context) (*TOTPPolicyConfig, error) {
	// 返回配置的副本
	configCopy := &TOTPPolicyConfig{
		DefaultPolicy: s.config.DefaultPolicy,
		RolePolicies:  make([]*TOTPPolicyRule, len(s.config.RolePolicies)),
	}

	for i, rule := range s.config.RolePolicies {
		configCopy.RolePolicies[i] = &TOTPPolicyRule{
			RoleName:    rule.RoleName,
			PolicyType:  rule.PolicyType,
			Description: rule.Description,
		}
	}

	return configCopy, nil
}

// getRolePolicyFromConfig 从配置中获取角色策略
func (s *TOTPPolicyServiceImpl) getRolePolicyFromConfig(roleName string) TOTPPolicyType {
	for _, rule := range s.config.RolePolicies {
		if strings.EqualFold(rule.RoleName, roleName) {
			return rule.PolicyType
		}
	}
	return s.config.DefaultPolicy
}

// isPolicyStricter 检查策略是否更严格
func (s *TOTPPolicyServiceImpl) isPolicyStricter(policy1, policy2 TOTPPolicyType) bool {
	policyLevels := map[TOTPPolicyType]int{
		TOTPPolicyOptional: 0,
		TOTPPolicyRequired: 1,
		TOTPPolicyEnforced: 2,
	}

	level1, exists1 := policyLevels[policy1]
	level2, exists2 := policyLevels[policy2]

	if !exists1 || !exists2 {
		return false
	}

	return level1 > level2
}

// isValidPolicyType 检查策略类型是否有效
func (s *TOTPPolicyServiceImpl) isValidPolicyType(policyType TOTPPolicyType) bool {
	validTypes := []TOTPPolicyType{
		TOTPPolicyOptional,
		TOTPPolicyRequired,
		TOTPPolicyEnforced,
	}

	for _, validType := range validTypes {
		if policyType == validType {
			return true
		}
	}
	return false
}

// TOTPComplianceChecker TOTP合规性检查器
type TOTPComplianceChecker struct {
	policyService TOTPPolicyService
}

// NewTOTPComplianceChecker 创建TOTP合规性检查器
func NewTOTPComplianceChecker(policyService TOTPPolicyService) *TOTPComplianceChecker {
	return &TOTPComplianceChecker{
		policyService: policyService,
	}
}

// CheckLoginCompliance 检查登录时的TOTP合规性
func (c *TOTPComplianceChecker) CheckLoginCompliance(ctx context.Context, userID string, totpEnabled bool) error {
	return c.policyService.ValidateUserTOTPCompliance(ctx, userID, totpEnabled)
}

// CheckEnforcedCompliance 检查强制TOTP合规性（阻止登录）
func (c *TOTPComplianceChecker) CheckEnforcedCompliance(ctx context.Context, userID string, totpEnabled bool) error {
	isEnforced, err := c.policyService.IsUserTOTPEnforced(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to check TOTP enforcement: %w", err)
	}

	if isEnforced && !totpEnabled {
		return sharedDomain.NewForbiddenError("TOTP is mandatory for your role. Please enable TOTP before attempting to login")
	}

	return nil
}

// GetUserPolicyInfo 获取用户策略信息（用于前端显示）
func (c *TOTPComplianceChecker) GetUserPolicyInfo(ctx context.Context, userID string) (*UserTOTPPolicyInfo, error) {
	policy, err := c.policyService.GetUserTOTPPolicy(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user TOTP policy: %w", err)
	}

	isRequired, err := c.policyService.IsUserTOTPRequired(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to check if TOTP is required: %w", err)
	}

	isEnforced, err := c.policyService.IsUserTOTPEnforced(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to check if TOTP is enforced: %w", err)
	}

	return &UserTOTPPolicyInfo{
		PolicyType:  string(policy),
		IsRequired:  isRequired,
		IsEnforced:  isEnforced,
		Description: c.getPolicyDescription(policy),
	}, nil
}

// getPolicyDescription 获取策略描述
func (c *TOTPComplianceChecker) getPolicyDescription(policy TOTPPolicyType) string {
	switch policy {
	case TOTPPolicyOptional:
		return "双因子认证是可选的，您可以选择启用以提高账户安全性"
	case TOTPPolicyRequired:
		return "根据您的角色，建议启用双因子认证以提高账户安全性"
	case TOTPPolicyEnforced:
		return "根据您的角色，必须启用双因子认证才能登录系统"
	default:
		return "未知的TOTP策略类型"
	}
}

// UserTOTPPolicyInfo 用户TOTP策略信息
type UserTOTPPolicyInfo struct {
	PolicyType  string `json:"policy_type"`
	IsRequired  bool   `json:"is_required"`
	IsEnforced  bool   `json:"is_enforced"`
	Description string `json:"description"`
}