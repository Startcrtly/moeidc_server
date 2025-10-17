package acl

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	shareddomain "moeserver/shared/domain"
	"moeserver/shared/infrastructure/logging"
)

// IdentityDataAntiCorruptionLayer 身份数据防腐层
// 负责隔离实名数据与业务数据，确保隐私保护
type IdentityDataAntiCorruptionLayer struct {
	privacyService domain.PrivacyProtectionService
	logger         logging.Logger
}

// NewIdentityDataAntiCorruptionLayer 创建身份数据防腐层
func NewIdentityDataAntiCorruptionLayer(
	privacyService domain.PrivacyProtectionService,
	logger logging.Logger,
) *IdentityDataAntiCorruptionLayer {
	return &IdentityDataAntiCorruptionLayer{
		privacyService: privacyService,
		logger:         logger,
	}
}

// IdentityDataRequest 身份数据请求
type IdentityDataRequest struct {
	RequesterID   string                 `json:"requester_id"`
	TargetUserID  string                 `json:"target_user_id"`
	AccessLevel   domain.AccessLevel     `json:"access_level"`
	Operation     string                 `json:"operation"`
	RequestReason string                 `json:"request_reason,omitempty"`
	Context       map[string]interface{} `json:"context,omitempty"`
}

// IdentityDataResponse 身份数据响应
type IdentityDataResponse struct {
	Data         interface{}        `json:"data"`
	AccessLevel  domain.AccessLevel `json:"access_level"`
	Timestamp    time.Time          `json:"timestamp"`
	Restrictions []string           `json:"restrictions,omitempty"`
}

// VerificationStatusRequest 认证状态查询请求
type VerificationStatusRequest struct {
	RequesterID string   `json:"requester_id"`
	UserIDs     []string `json:"user_ids"`
	Operation   string   `json:"operation"`
}

// VerificationStatusResponse 认证状态查询响应
type VerificationStatusResponse struct {
	Results   map[string]bool `json:"results"`
	Timestamp time.Time       `json:"timestamp"`
}

// ProcessIdentityDataRequest 处理身份数据请求
func (acl *IdentityDataAntiCorruptionLayer) ProcessIdentityDataRequest(
	ctx context.Context,
	request *IdentityDataRequest,
	encryptedData *domain.EncryptedVerificationData,
) (*IdentityDataResponse, error) {
	// 记录请求日志
	acl.logger.Info("Processing identity data request",
		logging.NewField("requester_id", request.RequesterID),
		logging.NewField("target_user_id", request.TargetUserID),
		logging.NewField("access_level", request.AccessLevel.String()),
		logging.NewField("operation", request.Operation),
	)

	// 检查访问权限
	if err := acl.privacyService.CheckAccessPermission(
		ctx,
		request.RequesterID,
		request.TargetUserID,
		request.AccessLevel,
	); err != nil {
		acl.logger.Error("Access permission denied",
			logging.NewField("requester_id", request.RequesterID),
			logging.NewField("target_user_id", request.TargetUserID),
			logging.NewField("access_level", request.AccessLevel.String()),
			logging.NewField("error", err.Error()),
		)
		return nil, shareddomain.NewForbiddenError("access denied: " + err.Error())
	}

	// 处理数据并应用隐私保护
	protectedData, err := acl.privacyService.ProcessIdentityDataByAccessLevel(
		ctx,
		encryptedData,
		request.AccessLevel,
	)
	if err != nil {
		acl.logger.Error("Failed to process identity data",
			logging.NewField("error", err.Error()),
		)
		return nil, fmt.Errorf("failed to process identity data: %w", err)
	}

	// 记录数据访问审计日志
	if err := acl.privacyService.LogDataAccess(
		ctx,
		request.RequesterID,
		request.TargetUserID,
		request.AccessLevel,
		request.Operation,
	); err != nil {
		acl.logger.Error("Failed to log data access",
			logging.NewField("error", err.Error()),
		)
		// 不因为审计日志失败而中断请求，但要记录错误
	}

	// 根据访问级别返回相应的数据
	var responseData interface{}
	var restrictions []string

	switch request.AccessLevel {
	case domain.AccessLevelPublic:
		responseData = protectedData.GetPublicView()
		restrictions = []string{"public_view_only", "no_personal_info"}
	case domain.AccessLevelBasic:
		responseData = protectedData.GetBasicView()
		restrictions = []string{"desensitized_data_only", "limited_personal_info"}
	case domain.AccessLevelFull:
		responseData = protectedData.GetFullView()
		restrictions = []string{"full_access_granted", "super_admin_only"}
	default:
		return nil, shareddomain.NewValidationError("invalid access level")
	}

	response := &IdentityDataResponse{
		Data:         responseData,
		AccessLevel:  request.AccessLevel,
		Timestamp:    time.Now(),
		Restrictions: restrictions,
	}

	acl.logger.Info("Identity data request processed successfully",
		logging.NewField("requester_id", request.RequesterID),
		logging.NewField("target_user_id", request.TargetUserID),
		logging.NewField("access_level", request.AccessLevel.String()),
		logging.NewField("restrictions_count", len(restrictions)),
	)

	return response, nil
}

// ProcessVerificationStatusRequest 处理认证状态查询请求
func (acl *IdentityDataAntiCorruptionLayer) ProcessVerificationStatusRequest(
	ctx context.Context,
	request *VerificationStatusRequest,
	statusChecker func(ctx context.Context, userIDs []string) (map[string]bool, error),
) (*VerificationStatusResponse, error) {
	// 记录请求日志
	acl.logger.Info("Processing verification status request",
		logging.NewField("requester_id", request.RequesterID),
		logging.NewField("user_count", len(request.UserIDs)),
		logging.NewField("operation", request.Operation),
	)

	// 验证请求参数
	if len(request.UserIDs) == 0 {
		return nil, shareddomain.NewValidationError("user IDs cannot be empty")
	}

	if len(request.UserIDs) > 100 { // 限制批量查询数量
		return nil, shareddomain.NewValidationError("too many user IDs in single request (max: 100)")
	}

	// 调用状态检查服务
	results, err := statusChecker(ctx, request.UserIDs)
	if err != nil {
		acl.logger.Error("Failed to check verification status",
			logging.NewField("error", err.Error()),
		)
		return nil, fmt.Errorf("failed to check verification status: %w", err)
	}

	// 记录状态查询审计日志
	for _, userID := range request.UserIDs {
		if err := acl.privacyService.LogDataAccess(
			ctx,
			request.RequesterID,
			userID,
			domain.AccessLevelPublic, // 状态查询属于公开级别
			request.Operation,
		); err != nil {
			acl.logger.Error("Failed to log status check access",
				logging.NewField("user_id", userID),
				logging.NewField("error", err.Error()),
			)
		}
	}

	response := &VerificationStatusResponse{
		Results:   results,
		Timestamp: time.Now(),
	}

	acl.logger.Info("Verification status request processed successfully",
		logging.NewField("requester_id", request.RequesterID),
		logging.NewField("results_count", len(results)),
	)

	return response, nil
}

// BusinessSystemAdapter 业务系统适配器
// 为业务系统提供安全的身份数据访问接口
type BusinessSystemAdapter struct {
	acl *IdentityDataAntiCorruptionLayer
}

// NewBusinessSystemAdapter 创建业务系统适配器
func NewBusinessSystemAdapter(acl *IdentityDataAntiCorruptionLayer) *BusinessSystemAdapter {
	return &BusinessSystemAdapter{
		acl: acl,
	}
}

// GetUserVerificationStatus 获取用户认证状态（业务系统安全接口）
func (adapter *BusinessSystemAdapter) GetUserVerificationStatus(
	ctx context.Context,
	requesterID string,
	userIDs []string,
) (map[string]bool, error) {
	request := &VerificationStatusRequest{
		RequesterID: requesterID,
		UserIDs:     userIDs,
		Operation:   "get_verification_status",
	}

	// 这里需要注入实际的状态检查函数
	// 在实际使用时，这个函数会从依赖注入容器中获取
	statusChecker := func(ctx context.Context, userIDs []string) (map[string]bool, error) {
		// 这里应该调用实际的认证状态服务
		// 为了演示，返回空结果
		results := make(map[string]bool)
		for _, userID := range userIDs {
			results[userID] = false // 默认未认证
		}
		return results, nil
	}

	response, err := adapter.acl.ProcessVerificationStatusRequest(ctx, request, statusChecker)
	if err != nil {
		return nil, err
	}

	return response.Results, nil
}

// GetUserBasicIdentityInfo 获取用户基础身份信息（脱敏）
func (adapter *BusinessSystemAdapter) GetUserBasicIdentityInfo(
	ctx context.Context,
	requesterID string,
	targetUserID string,
	encryptedData *domain.EncryptedVerificationData,
) (interface{}, error) {
	request := &IdentityDataRequest{
		RequesterID:  requesterID,
		TargetUserID: targetUserID,
		AccessLevel:  domain.AccessLevelBasic,
		Operation:    "get_basic_identity_info",
	}

	response, err := adapter.acl.ProcessIdentityDataRequest(ctx, request, encryptedData)
	if err != nil {
		return nil, err
	}

	return response.Data, nil
}

// GetUserFullIdentityInfo 获取用户完整身份信息（仅超级管理员）
func (adapter *BusinessSystemAdapter) GetUserFullIdentityInfo(
	ctx context.Context,
	requesterID string,
	targetUserID string,
	encryptedData *domain.EncryptedVerificationData,
) (interface{}, error) {
	request := &IdentityDataRequest{
		RequesterID:  requesterID,
		TargetUserID: targetUserID,
		AccessLevel:  domain.AccessLevelFull,
		Operation:    "get_full_identity_info",
	}

	response, err := adapter.acl.ProcessIdentityDataRequest(ctx, request, encryptedData)
	if err != nil {
		return nil, err
	}

	return response.Data, nil
}

// DataIsolationBarrier 数据隔离屏障
// 确保实名数据不会意外泄露到业务系统
type DataIsolationBarrier struct {
	allowedOperations map[string]bool
	logger            logging.Logger
}

// NewDataIsolationBarrier 创建数据隔离屏障
func NewDataIsolationBarrier(logger logging.Logger) *DataIsolationBarrier {
	allowedOperations := map[string]bool{
		"get_verification_status":   true,
		"get_basic_identity_info":   true,
		"get_full_identity_info":    true,
		"check_identity_duplicate":  true,
		"search_by_hashed_identity": true,
	}

	return &DataIsolationBarrier{
		allowedOperations: allowedOperations,
		logger:            logger,
	}
}

// ValidateOperation 验证操作是否被允许
func (barrier *DataIsolationBarrier) ValidateOperation(operation string) error {
	if !barrier.allowedOperations[operation] {
		barrier.logger.Error("Unauthorized operation attempted",
			logging.NewField("operation", operation),
		)
		return shareddomain.NewForbiddenError("operation not allowed: " + operation)
	}
	return nil
}

// SanitizeResponse 清理响应数据，确保不包含敏感信息
func (barrier *DataIsolationBarrier) SanitizeResponse(response interface{}, accessLevel domain.AccessLevel) interface{} {
	// 根据访问级别清理响应数据
	// 这里可以实现更复杂的数据清理逻辑

	switch accessLevel {
	case domain.AccessLevelPublic:
		// 确保公开级别的响应不包含任何个人信息
		if publicData, ok := response.(*domain.PublicIdentityData); ok {
			return publicData
		}
	case domain.AccessLevelBasic:
		// 确保基础级别的响应只包含脱敏信息
		if basicData, ok := response.(*domain.DesensitizedIdentityData); ok {
			return basicData
		}
	case domain.AccessLevelFull:
		// 完整级别可以返回所有信息
		return response
	}

	// 如果数据类型不匹配访问级别，返回空数据以确保安全
	barrier.logger.Error("Response data type mismatch with access level",
		logging.NewField("access_level", accessLevel.String()),
		logging.NewField("response_type", fmt.Sprintf("%T", response)),
	)

	return nil
}
