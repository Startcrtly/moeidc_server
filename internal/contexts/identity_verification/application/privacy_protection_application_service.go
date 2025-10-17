package application

import (
	"context"
	"fmt"
	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/internal/contexts/identity_verification/infrastructure/acl"
	"moeserver/shared/infrastructure/logging"
	"time"
)

// PrivacyProtectionApplicationService 隐私保护应用服务
type PrivacyProtectionApplicationService struct {
	privacyService domain.PrivacyProtectionService
	dataACL        *acl.IdentityDataAntiCorruptionLayer
	businessAdapter *acl.BusinessSystemAdapter
	isolationBarrier *acl.DataIsolationBarrier
	logger         logging.Logger
}

// NewPrivacyProtectionApplicationService 创建隐私保护应用服务
func NewPrivacyProtectionApplicationService(
	privacyService domain.PrivacyProtectionService,
	dataACL *acl.IdentityDataAntiCorruptionLayer,
	businessAdapter *acl.BusinessSystemAdapter,
	isolationBarrier *acl.DataIsolationBarrier,
	logger logging.Logger,
) *PrivacyProtectionApplicationService {
	return &PrivacyProtectionApplicationService{
		privacyService:   privacyService,
		dataACL:          dataACL,
		businessAdapter:  businessAdapter,
		isolationBarrier: isolationBarrier,
		logger:           logger,
	}
}

// GetProtectedIdentityDataCommand 获取受保护身份数据命令
type GetProtectedIdentityDataCommand struct {
	RequesterID   string                `json:"requester_id"`
	TargetUserID  string                `json:"target_user_id"`
	AccessLevel   domain.AccessLevel    `json:"access_level"`
	Operation     string                `json:"operation"`
	RequestReason string                `json:"request_reason,omitempty"`
	Context       map[string]interface{} `json:"context,omitempty"`
}

// GetProtectedIdentityDataResponse 获取受保护身份数据响应
type GetProtectedIdentityDataResponse struct {
	Data         interface{}        `json:"data"`
	AccessLevel  domain.AccessLevel `json:"access_level"`
	Restrictions []string           `json:"restrictions,omitempty"`
	Timestamp    time.Time          `json:"timestamp"`
}

// BatchVerificationStatusCommand 批量认证状态查询命令
type BatchVerificationStatusCommand struct {
	RequesterID string   `json:"requester_id"`
	UserIDs     []string `json:"user_ids"`
	Operation   string   `json:"operation"`
}

// BatchVerificationStatusResponse 批量认证状态查询响应
type BatchVerificationStatusResponse struct {
	Results   map[string]bool `json:"results"`
	Timestamp time.Time       `json:"timestamp"`
}

// GetProtectedIdentityData 获取受保护的身份数据
func (s *PrivacyProtectionApplicationService) GetProtectedIdentityData(
	ctx context.Context,
	cmd *GetProtectedIdentityDataCommand,
) (*GetProtectedIdentityDataResponse, error) {
	s.logger.Info("Processing protected identity data request",
		logging.NewField("requester_id", cmd.RequesterID),
		logging.NewField("target_user_id", cmd.TargetUserID),
		logging.NewField("access_level", cmd.AccessLevel.String()),
		logging.NewField("operation", cmd.Operation),
	)

	// 验证操作是否被允许
	if err := s.isolationBarrier.ValidateOperation(cmd.Operation); err != nil {
		return nil, err
	}

	// 查询目标用户的加密认证数据
	// 这里需要从仓储获取数据，为了演示先创建模拟数据
	encryptedData, err := s.getEncryptedVerificationData(ctx, cmd.TargetUserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get encrypted verification data: %w", err)
	}

	if encryptedData == nil {
		return &GetProtectedIdentityDataResponse{
			Data: &domain.PublicIdentityData{
				HasVerification: false,
				Status:          "not_submitted",
			},
			AccessLevel: domain.AccessLevelPublic,
			Timestamp:   time.Now(),
		}, nil
	}

	// 通过防腐层处理请求
	aclRequest := &acl.IdentityDataRequest{
		RequesterID:   cmd.RequesterID,
		TargetUserID:  cmd.TargetUserID,
		AccessLevel:   cmd.AccessLevel,
		Operation:     cmd.Operation,
		RequestReason: cmd.RequestReason,
		Context:       cmd.Context,
	}

	aclResponse, err := s.dataACL.ProcessIdentityDataRequest(ctx, aclRequest, encryptedData)
	if err != nil {
		return nil, err
	}

	// 清理响应数据
	sanitizedData := s.isolationBarrier.SanitizeResponse(aclResponse.Data, cmd.AccessLevel)

	response := &GetProtectedIdentityDataResponse{
		Data:         sanitizedData,
		AccessLevel:  aclResponse.AccessLevel,
		Restrictions: aclResponse.Restrictions,
		Timestamp:    aclResponse.Timestamp,
	}

	s.logger.Info("Protected identity data request processed successfully",
		logging.NewField("requester_id", cmd.RequesterID),
		logging.NewField("target_user_id", cmd.TargetUserID),
		logging.NewField("access_level", cmd.AccessLevel.String()),
	)

	return response, nil
}

// BatchCheckVerificationStatus 批量检查认证状态
func (s *PrivacyProtectionApplicationService) BatchCheckVerificationStatus(
	ctx context.Context,
	cmd *BatchVerificationStatusCommand,
) (*BatchVerificationStatusResponse, error) {
	s.logger.Info("Processing batch verification status request",
		logging.NewField("requester_id", cmd.RequesterID),
		logging.NewField("user_count", len(cmd.UserIDs)),
		logging.NewField("operation", cmd.Operation),
	)

	// 验证操作是否被允许
	if err := s.isolationBarrier.ValidateOperation(cmd.Operation); err != nil {
		return nil, err
	}

	// 通过业务系统适配器处理请求
	results, err := s.businessAdapter.GetUserVerificationStatus(ctx, cmd.RequesterID, cmd.UserIDs)
	if err != nil {
		return nil, err
	}

	response := &BatchVerificationStatusResponse{
		Results:   results,
		Timestamp: time.Now(),
	}

	s.logger.Info("Batch verification status request processed successfully",
		logging.NewField("requester_id", cmd.RequesterID),
		logging.NewField("results_count", len(results)),
	)

	return response, nil
}

// GetDesensitizedIdentityInfo 获取脱敏身份信息（管理员接口）
func (s *PrivacyProtectionApplicationService) GetDesensitizedIdentityInfo(
	ctx context.Context,
	requesterID, targetUserID string,
) (*domain.DesensitizedIdentityData, error) {
	cmd := &GetProtectedIdentityDataCommand{
		RequesterID:  requesterID,
		TargetUserID: targetUserID,
		AccessLevel:  domain.AccessLevelBasic,
		Operation:    "get_basic_identity_info",
	}

	response, err := s.GetProtectedIdentityData(ctx, cmd)
	if err != nil {
		return nil, err
	}

	if desensitizedData, ok := response.Data.(*domain.DesensitizedIdentityData); ok {
		return desensitizedData, nil
	}

	return nil, fmt.Errorf("unexpected response data type")
}

// GetFullIdentityInfo 获取完整身份信息（超级管理员接口）
func (s *PrivacyProtectionApplicationService) GetFullIdentityInfo(
	ctx context.Context,
	requesterID, targetUserID string,
) (*domain.FullIdentityData, error) {
	cmd := &GetProtectedIdentityDataCommand{
		RequesterID:  requesterID,
		TargetUserID: targetUserID,
		AccessLevel:  domain.AccessLevelFull,
		Operation:    "get_full_identity_info",
	}

	response, err := s.GetProtectedIdentityData(ctx, cmd)
	if err != nil {
		return nil, err
	}

	if fullData, ok := response.Data.(*domain.FullIdentityData); ok {
		return fullData, nil
	}

	return nil, fmt.Errorf("unexpected response data type")
}

// CheckUserVerificationStatus 检查单个用户认证状态
func (s *PrivacyProtectionApplicationService) CheckUserVerificationStatus(
	ctx context.Context,
	requesterID, userID string,
) (bool, error) {
	cmd := &BatchVerificationStatusCommand{
		RequesterID: requesterID,
		UserIDs:     []string{userID},
		Operation:   "get_verification_status",
	}

	response, err := s.BatchCheckVerificationStatus(ctx, cmd)
	if err != nil {
		return false, err
	}

	if status, exists := response.Results[userID]; exists {
		return status, nil
	}

	return false, fmt.Errorf("user status not found in response")
}

// SearchByHashedIdentity 通过哈希身份信息搜索（去重检查）
func (s *PrivacyProtectionApplicationService) SearchByHashedIdentity(
	ctx context.Context,
	requesterID, hashedRealName, hashedIDNumber string,
) ([]string, error) {
	s.logger.Info("Processing hashed identity search",
		logging.NewField("requester_id", requesterID),
		logging.NewField("has_name_hash", hashedRealName != ""),
		logging.NewField("has_id_hash", hashedIDNumber != ""),
	)

	// 验证操作权限
	if err := s.isolationBarrier.ValidateOperation("search_by_hashed_identity"); err != nil {
		return nil, err
	}

	// 这里应该调用仓储层进行哈希搜索
	// 为了演示，返回空结果
	userIDs, err := s.searchByHashedIdentityInRepository(ctx, hashedRealName, hashedIDNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to search by hashed identity: %w", err)
	}

	// 记录搜索审计日志
	for _, userID := range userIDs {
		if err := s.privacyService.LogDataAccess(
			ctx,
			requesterID,
			userID,
			domain.AccessLevelPublic, // 哈希搜索属于公开级别
			"search_by_hashed_identity",
		); err != nil {
			s.logger.Error("Failed to log hashed identity search",
				logging.NewField("user_id", userID),
				logging.NewField("error", err.Error()),
			)
		}
	}

	s.logger.Info("Hashed identity search completed",
		logging.NewField("requester_id", requesterID),
		logging.NewField("results_count", len(userIDs)),
	)

	return userIDs, nil
}

// 辅助方法：获取加密认证数据（需要注入实际的仓储实现）
func (s *PrivacyProtectionApplicationService) getEncryptedVerificationData(
	ctx context.Context,
	userID string,
) (*domain.EncryptedVerificationData, error) {
	// 这里应该从仓储获取数据
	// 为了演示，返回nil表示用户没有认证数据
	s.logger.Debug("Getting encrypted verification data",
		logging.NewField("user_id", userID),
	)
	
	// 实际实现中，这里会调用：
	// return s.verificationRepository.GetByUserID(ctx, userID)
	return nil, nil
}

// 辅助方法：通过哈希身份信息搜索（需要注入实际的仓储实现）
func (s *PrivacyProtectionApplicationService) searchByHashedIdentityInRepository(
	ctx context.Context,
	hashedRealName, hashedIDNumber string,
) ([]string, error) {
	// 这里应该从仓储搜索数据
	// 为了演示，返回空结果
	s.logger.Debug("Searching by hashed identity in repository",
		logging.NewField("has_name_hash", hashedRealName != ""),
		logging.NewField("has_id_hash", hashedIDNumber != ""),
	)
	
	// 实际实现中，这里会调用：
	// return s.verificationRepository.SearchByHashedIdentity(ctx, hashedRealName, hashedIDNumber)
	return []string{}, nil
}

// DataAccessAuditCommand 数据访问审计命令
type DataAccessAuditCommand struct {
	AccessorID   string                 `json:"accessor_id"`
	TargetUserID string                 `json:"target_user_id"`
	AccessLevel  domain.AccessLevel     `json:"access_level"`
	Operation    string                 `json:"operation"`
	Details      map[string]interface{} `json:"details,omitempty"`
}

// LogDataAccess 记录数据访问审计日志
func (s *PrivacyProtectionApplicationService) LogDataAccess(
	ctx context.Context,
	cmd *DataAccessAuditCommand,
) error {
	return s.privacyService.LogDataAccess(
		ctx,
		cmd.AccessorID,
		cmd.TargetUserID,
		cmd.AccessLevel,
		cmd.Operation,
	)
}

// PrivacyProtectionServiceFactory 隐私保护服务工厂
type PrivacyProtectionServiceFactory struct {
	logger logging.Logger
}

// NewPrivacyProtectionServiceFactory 创建隐私保护服务工厂
func NewPrivacyProtectionServiceFactory(logger logging.Logger) *PrivacyProtectionServiceFactory {
	return &PrivacyProtectionServiceFactory{
		logger: logger,
	}
}

// CreatePrivacyProtectionApplicationService 创建隐私保护应用服务
func (f *PrivacyProtectionServiceFactory) CreatePrivacyProtectionApplicationService(
	privacyService domain.PrivacyProtectionService,
) *PrivacyProtectionApplicationService {
	// 创建防腐层
	dataACL := acl.NewIdentityDataAntiCorruptionLayer(privacyService, f.logger)
	
	// 创建业务系统适配器
	businessAdapter := acl.NewBusinessSystemAdapter(dataACL)
	
	// 创建数据隔离屏障
	isolationBarrier := acl.NewDataIsolationBarrier(f.logger)
	
	return NewPrivacyProtectionApplicationService(
		privacyService,
		dataACL,
		businessAdapter,
		isolationBarrier,
		f.logger,
	)
}