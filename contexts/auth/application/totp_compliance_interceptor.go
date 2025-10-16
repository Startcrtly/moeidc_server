package application

import (
	"context"
	"fmt"

	rbacApp "moeserver/contexts/rbac/application"
	sharedDomain "moeserver/shared/domain"
)

// TOTPComplianceInterceptor TOTP合规性拦截器
type TOTPComplianceInterceptor struct {
	totpPolicyService    rbacApp.TOTPPolicyService
	complianceChecker    *rbacApp.TOTPComplianceChecker
}

// NewTOTPComplianceInterceptor 创建TOTP合规性拦截器
func NewTOTPComplianceInterceptor(
	totpPolicyService rbacApp.TOTPPolicyService,
) *TOTPComplianceInterceptor {
	return &TOTPComplianceInterceptor{
		totpPolicyService: totpPolicyService,
		complianceChecker: rbacApp.NewTOTPComplianceChecker(totpPolicyService),
	}
}

// InterceptLogin 拦截登录过程进行TOTP合规性检查
func (i *TOTPComplianceInterceptor) InterceptLogin(ctx context.Context, userID string, totpEnabled bool) (*LoginInterceptionResult, error) {
	// 检查用户的TOTP策略
	policy, err := i.totpPolicyService.GetUserTOTPPolicy(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user TOTP policy: %w", err)
	}

	result := &LoginInterceptionResult{
		UserID:           userID,
		TOTPPolicy:       string(policy),
		TOTPEnabled:      totpEnabled,
		AllowLogin:       true,
		RequiresTOTP:     false,
		PolicyViolation:  false,
		Message:          "",
	}

	switch policy {
	case rbacApp.TOTPPolicyOptional:
		// 可选策略，允许登录
		result.AllowLogin = true
		result.Message = "TOTP is optional for your account"
		
	case rbacApp.TOTPPolicyRequired:
		// 必需策略，建议启用但允许登录
		result.AllowLogin = true
		result.RequiresTOTP = true
		if !totpEnabled {
			result.PolicyViolation = true
			result.Message = "TOTP is recommended for your role. Please consider enabling it for better security"
		} else {
			result.Message = "TOTP is enabled as recommended for your role"
		}
		
	case rbacApp.TOTPPolicyEnforced:
		// 强制策略，必须启用TOTP
		result.RequiresTOTP = true
		if !totpEnabled {
			result.AllowLogin = false
			result.PolicyViolation = true
			result.Message = "TOTP is mandatory for your role. Please enable TOTP before attempting to login"
		} else {
			result.AllowLogin = true
			result.Message = "TOTP is enabled as required for your role"
		}
		
	default:
		return nil, sharedDomain.NewValidationError("unknown TOTP policy type")
	}

	return result, nil
}

// CheckPreLoginCompliance 检查登录前的TOTP合规性
func (i *TOTPComplianceInterceptor) CheckPreLoginCompliance(ctx context.Context, userID string, totpEnabled bool) error {
	// 使用合规性检查器进行强制合规性检查
	return i.complianceChecker.CheckEnforcedCompliance(ctx, userID, totpEnabled)
}

// GetUserPolicyInfo 获取用户策略信息
func (i *TOTPComplianceInterceptor) GetUserPolicyInfo(ctx context.Context, userID string) (*rbacApp.UserTOTPPolicyInfo, error) {
	return i.complianceChecker.GetUserPolicyInfo(ctx, userID)
}

// ValidatePostLoginCompliance 验证登录后的TOTP合规性
func (i *TOTPComplianceInterceptor) ValidatePostLoginCompliance(ctx context.Context, userID string, totpEnabled bool) (*ComplianceValidationResult, error) {
	err := i.totpPolicyService.ValidateUserTOTPCompliance(ctx, userID, totpEnabled)
	
	result := &ComplianceValidationResult{
		UserID:      userID,
		TOTPEnabled: totpEnabled,
		IsCompliant: err == nil,
		Message:     "",
	}

	if err != nil {
		result.Message = err.Error()
		
		// 区分不同类型的错误
		if sharedDomain.IsForbiddenError(err) {
			result.Severity = "error"
			result.ActionRequired = "enable_totp"
		} else if sharedDomain.IsBusinessRuleError(err) {
			result.Severity = "warning"
			result.ActionRequired = "recommend_totp"
		} else {
			result.Severity = "info"
			result.ActionRequired = "none"
		}
	} else {
		result.Message = "User is compliant with TOTP policy"
		result.Severity = "info"
		result.ActionRequired = "none"
	}

	return result, nil
}

// LoginInterceptionResult 登录拦截结果
type LoginInterceptionResult struct {
	UserID          string `json:"user_id"`
	TOTPPolicy      string `json:"totp_policy"`
	TOTPEnabled     bool   `json:"totp_enabled"`
	AllowLogin      bool   `json:"allow_login"`
	RequiresTOTP    bool   `json:"requires_totp"`
	PolicyViolation bool   `json:"policy_violation"`
	Message         string `json:"message"`
}

// ComplianceValidationResult 合规性验证结果
type ComplianceValidationResult struct {
	UserID         string `json:"user_id"`
	TOTPEnabled    bool   `json:"totp_enabled"`
	IsCompliant    bool   `json:"is_compliant"`
	Message        string `json:"message"`
	Severity       string `json:"severity"`       // "info", "warning", "error"
	ActionRequired string `json:"action_required"` // "none", "recommend_totp", "enable_totp"
}

// TOTPPolicyEnforcer TOTP策略执行器
type TOTPPolicyEnforcer struct {
	interceptor *TOTPComplianceInterceptor
}

// NewTOTPPolicyEnforcer 创建TOTP策略执行器
func NewTOTPPolicyEnforcer(interceptor *TOTPComplianceInterceptor) *TOTPPolicyEnforcer {
	return &TOTPPolicyEnforcer{
		interceptor: interceptor,
	}
}

// EnforceLoginPolicy 执行登录策略
func (e *TOTPPolicyEnforcer) EnforceLoginPolicy(ctx context.Context, userID string, totpEnabled bool) error {
	result, err := e.interceptor.InterceptLogin(ctx, userID, totpEnabled)
	if err != nil {
		return fmt.Errorf("failed to intercept login: %w", err)
	}

	if !result.AllowLogin {
		return sharedDomain.NewForbiddenError(result.Message)
	}

	return nil
}

// CheckMandatoryTOTP 检查强制TOTP要求
func (e *TOTPPolicyEnforcer) CheckMandatoryTOTP(ctx context.Context, userID string, totpEnabled bool) error {
	return e.interceptor.CheckPreLoginCompliance(ctx, userID, totpEnabled)
}

// GetPolicyViolationInfo 获取策略违规信息
func (e *TOTPPolicyEnforcer) GetPolicyViolationInfo(ctx context.Context, userID string, totpEnabled bool) (*PolicyViolationInfo, error) {
	result, err := e.interceptor.InterceptLogin(ctx, userID, totpEnabled)
	if err != nil {
		return nil, fmt.Errorf("failed to check policy violation: %w", err)
	}

	return &PolicyViolationInfo{
		HasViolation:    result.PolicyViolation,
		IsBlocking:      !result.AllowLogin,
		PolicyType:      result.TOTPPolicy,
		Message:         result.Message,
		RequiresTOTP:    result.RequiresTOTP,
		RecommendAction: e.getRecommendedAction(result),
	}, nil
}

// getRecommendedAction 获取推荐操作
func (e *TOTPPolicyEnforcer) getRecommendedAction(result *LoginInterceptionResult) string {
	if !result.AllowLogin {
		return "必须启用TOTP才能登录"
	}
	
	if result.PolicyViolation && result.RequiresTOTP {
		return "建议启用TOTP以符合安全策略"
	}
	
	if result.RequiresTOTP && result.TOTPEnabled {
		return "已符合TOTP安全策略"
	}
	
	return "可选择启用TOTP以提高安全性"
}

// PolicyViolationInfo 策略违规信息
type PolicyViolationInfo struct {
	HasViolation    bool   `json:"has_violation"`
	IsBlocking      bool   `json:"is_blocking"`
	PolicyType      string `json:"policy_type"`
	Message         string `json:"message"`
	RequiresTOTP    bool   `json:"requires_totp"`
	RecommendAction string `json:"recommend_action"`
}