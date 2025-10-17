package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"
)

// IdentityVerificationService 实名认证应用服务
type IdentityVerificationService struct {
	repo          domain.IdentityVerificationRepository
	auditRepo     domain.AuditLogRepository
	encryptionSvc domain.EncryptionService
	statusCache   VerificationStatusCache
	eventBus      events.EventBus
	logger        logging.Logger
}

// NewIdentityVerificationService 创建实名认证应用服务
func NewIdentityVerificationService(
	repo domain.IdentityVerificationRepository,
	auditRepo domain.AuditLogRepository,
	encryptionSvc domain.EncryptionService,
	statusCache VerificationStatusCache,
	eventBus events.EventBus,
	logger logging.Logger,
) *IdentityVerificationService {
	return &IdentityVerificationService{
		repo:          repo,
		auditRepo:     auditRepo,
		encryptionSvc: encryptionSvc,
		statusCache:   statusCache,
		eventBus:      eventBus,
		logger:        logger,
	}
}

// SubmitVerification 提交实名认证
func (s *IdentityVerificationService) SubmitVerification(ctx context.Context, cmd *SubmitVerificationCommand) (*SubmitVerificationResponse, error) {
	s.logger.Info("Starting verification submission",
		logging.NewField("user_id", cmd.UserID),
		logging.NewField("request_id", cmd.RequestID))

	// 1. 验证输入参数
	if err := s.validateSubmitCommand(cmd); err != nil {
		s.logger.Error("Invalid submit command",
			logging.NewField("error", err),
			logging.NewField("user_id", cmd.UserID))
		return nil, err
	}

	// 2. 检查用户是否已有认证记录
	exists, err := s.repo.ExistsByUserID(ctx, cmd.UserID)
	if err != nil {
		s.logger.Error("Failed to check existing verification",
			logging.NewField("error", err),
			logging.NewField("user_id", cmd.UserID))
		return nil, NewInfrastructureError("failed to check existing verification", err)
	}

	if exists {
		s.logger.Warn("Verification already exists",
			logging.NewField("user_id", cmd.UserID))
		return nil, NewBusinessRuleError("verification already exists for this user", ErrVerificationAlreadyExists)
	}

	// 3. 验证身份证号码格式和重复性
	hashedRealName, hashedIDNumber, err := domain.CreateHashedData(cmd.RealName, cmd.IDNumber)
	if err != nil {
		s.logger.Error("Failed to create hashed data",
			logging.NewField("error", err),
			logging.NewField("user_id", cmd.UserID))
		return nil, NewValidationError("invalid verification data", err.Error())
	}

	// 检查身份证号码是否已被其他用户使用
	existingVerification, err := s.repo.FindByHashedIDNumber(ctx, hashedIDNumber)
	if err == nil && existingVerification != nil && existingVerification.UserID() != cmd.UserID {
		s.logger.Warn("ID number already registered",
			logging.NewField("user_id", cmd.UserID),
			logging.NewField("existing_user", existingVerification.UserID()))
		return nil, NewBusinessRuleError("ID number already registered by another user", ErrDuplicateIDNumber)
	}

	// 4. 加密敏感数据
	encryptedRealName, keyVersion1, err := s.encryptionSvc.EncryptData(ctx, cmd.RealName)
	if err != nil {
		s.logger.Error("Failed to encrypt real name",
			logging.NewField("error", err),
			logging.NewField("user_id", cmd.UserID))
		return nil, NewInfrastructureError("failed to encrypt verification data", err)
	}

	encryptedIDNumber, keyVersion2, err := s.encryptionSvc.EncryptData(ctx, cmd.IDNumber)
	if err != nil {
		s.logger.Error("Failed to encrypt ID number",
			logging.NewField("error", err),
			logging.NewField("user_id", cmd.UserID))
		return nil, NewInfrastructureError("failed to encrypt verification data", err)
	}

	// 确保使用相同的密钥版本
	keyVersion := keyVersion1
	if keyVersion2 > keyVersion1 {
		keyVersion = keyVersion2
		// 重新加密真实姓名以使用最新密钥版本
		encryptedRealName, _, err = s.encryptionSvc.EncryptData(ctx, cmd.RealName)
		if err != nil {
			s.logger.Error("Failed to re-encrypt real name",
				logging.NewField("error", err),
				logging.NewField("user_id", cmd.UserID))
			return nil, NewInfrastructureError("failed to encrypt verification data", err)
		}
	}

	// 5. 创建加密认证数据
	verificationData, err := domain.NewEncryptedVerificationData(
		encryptedRealName,
		encryptedIDNumber,
		hashedRealName,
		hashedIDNumber,
		keyVersion,
	)
	if err != nil {
		s.logger.Error("Failed to create verification data",
			logging.NewField("error", err),
			logging.NewField("user_id", cmd.UserID))
		return nil, NewValidationError("failed to create verification data", err.Error())
	}

	// 6. 创建实名认证聚合根
	verification, err := domain.NewIdentityVerification(cmd.UserID, verificationData)
	if err != nil {
		s.logger.Error("Failed to create verification",
			logging.NewField("error", err),
			logging.NewField("user_id", cmd.UserID))
		return nil, NewValidationError("failed to create verification", err.Error())
	}

	// 7. 保存到仓储
	if err := s.repo.Save(ctx, verification); err != nil {
		s.logger.Error("Failed to save verification",
			logging.NewField("error", err),
			logging.NewField("user_id", cmd.UserID))
		return nil, NewInfrastructureError("failed to save verification", err)
	}

	// 8. 发布领域事件
	if err := s.publishDomainEvents(ctx, verification); err != nil {
		s.logger.Error("Failed to publish domain events",
			logging.NewField("error", err),
			logging.NewField("verification_id", verification.ID()))
		// 不返回错误，因为核心业务已完成
	}

	// 9. 记录审计日志
	if err := s.saveAuditLog(ctx, verification.ID(), cmd.UserID, "submitted", cmd.UserID, "user", map[string]interface{}{
		"status":       verification.Status().String(),
		"submitted_at": verification.SubmittedAt(),
		"request_id":   cmd.RequestID,
	}, cmd.IPAddress, cmd.UserAgent); err != nil {
		s.logger.Error("Failed to save audit log",
			logging.NewField("error", err),
			logging.NewField("verification_id", verification.ID()))
		// 不返回错误，因为核心业务已完成
	}

	s.logger.Info("Verification submitted successfully",
		logging.NewField("verification_id", verification.ID()),
		logging.NewField("user_id", cmd.UserID))

	return &SubmitVerificationResponse{
		VerificationID: verification.ID(),
		Status:         verification.Status().String(),
		SubmittedAt:    verification.SubmittedAt(),
		Message:        "实名认证申请已提交，请等待审核",
	}, nil
}

// IsUserVerified 检查用户是否已认证（快速查询）
func (s *IdentityVerificationService) IsUserVerified(ctx context.Context, userID string) (bool, error) {
	if userID == "" {
		return false, NewValidationError("user ID cannot be empty", "")
	}

	// 1. 尝试从缓存获取
	if isVerified, found, err := s.statusCache.GetVerificationStatus(ctx, userID); err == nil && found {
		return isVerified, nil
	}

	// 2. 从数据库查询
	isVerified, err := s.repo.IsUserVerified(ctx, userID)
	if err != nil {
		s.logger.Error("Failed to check user verification status",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
		return false, NewInfrastructureError("failed to check verification status", err)
	}

	// 3. 更新缓存
	if err := s.statusCache.SetVerificationStatus(ctx, userID, isVerified, 15*time.Minute); err != nil {
		s.logger.Warn("Failed to update verification status cache",
			logging.NewField("error", err),
			logging.NewField("user_id", userID))
		// 不返回错误，因为核心查询已完成
	}

	return isVerified, nil
}

// GetVerificationStatus 获取用户认证状态详情
func (s *IdentityVerificationService) GetVerificationStatus(ctx context.Context, query *GetVerificationStatusQuery) (*VerificationStatusResponse, error) {
	if query.UserID == "" {
		return nil, NewValidationError("user ID cannot be empty", "")
	}

	verification, err := s.repo.FindByUserID(ctx, query.UserID)
	if err != nil {
		s.logger.Error("Failed to find verification",
			logging.NewField("error", err),
			logging.NewField("user_id", query.UserID))
		return nil, NewInfrastructureError("failed to find verification", err)
	}

	if verification == nil {
		return &VerificationStatusResponse{
			UserID:     query.UserID,
			Status:     "not_submitted",
			IsVerified: false,
		}, nil
	}

	submittedAt := verification.SubmittedAt()
	response := &VerificationStatusResponse{
		UserID:          verification.UserID(),
		Status:          verification.Status().String(),
		IsVerified:      verification.IsVerified(),
		SubmittedAt:     &submittedAt,
		RejectionReason: verification.RejectionReason(),
	}

	if verification.VerifiedAt() != nil {
		response.VerifiedAt = verification.VerifiedAt()
	}

	if verification.RejectedAt() != nil {
		response.RejectedAt = verification.RejectedAt()
	}

	return response, nil
}

// publishDomainEvents 发布领域事件
func (s *IdentityVerificationService) publishDomainEvents(ctx context.Context, aggregate *domain.IdentityVerification) error {
	events := aggregate.DomainEvents()
	for _, event := range events {
		if err := s.eventBus.Publish(ctx, event); err != nil {
			return err
		}
	}
	aggregate.ClearDomainEvents()
	return nil
}

// saveAuditLog 保存审计日志
func (s *IdentityVerificationService) saveAuditLog(
	ctx context.Context,
	verificationID, userID, action, actorID, actorType string,
	details map[string]interface{},
	ipAddress, userAgent string,
) error {
	auditLog := &domain.AuditLog{
		ID:             fmt.Sprintf("%d", time.Now().UnixNano()), // 简单的ID生成
		EventType:      "identity_verification",
		VerificationID: verificationID,
		UserID:         userID,
		ActorID:        actorID,
		ActorType:      actorType,
		Action:         action,
		Details:        details,
		IPAddress:      ipAddress,
		UserAgent:      userAgent,
		Timestamp:      time.Now().Unix(),
		CreatedAt:      time.Now().Unix(),
	}

	return s.auditRepo.SaveAuditLog(ctx, *auditLog)
}

// validateSubmitCommand 验证提交命令
func (s *IdentityVerificationService) validateSubmitCommand(cmd *SubmitVerificationCommand) error {
	if cmd.UserID == "" {
		return NewValidationError("user ID cannot be empty", "")
	}

	if cmd.RealName == "" {
		return NewValidationError("real name cannot be empty", "")
	}

	if cmd.IDNumber == "" {
		return NewValidationError("ID number cannot be empty", "")
	}

	// 验证真实姓名格式
	if err := domain.ValidateRealName(cmd.RealName); err != nil {
		return NewValidationError("invalid real name format", err.Error())
	}

	// 验证身份证号码格式
	if err := domain.ValidateIDNumber(cmd.IDNumber); err != nil {
		return NewValidationError("invalid ID number format", err.Error())
	}

	return nil
}

// maskSensitiveData 脱敏敏感数据
func (s *IdentityVerificationService) maskSensitiveData(realName, idNumber string) (string, string) {
	maskedName := s.maskRealName(realName)
	maskedID := s.maskIDNumber(idNumber)
	return maskedName, maskedID
}

// maskRealName 脱敏真实姓名
func (s *IdentityVerificationService) maskRealName(realName string) string {
	if realName == "" {
		return ""
	}

	runes := []rune(realName)
	if len(runes) <= 2 {
		return string(runes[0]) + "*"
	}

	// 保留首尾字符，中间用*替换
	masked := make([]rune, len(runes))
	masked[0] = runes[0]
	masked[len(runes)-1] = runes[len(runes)-1]

	for i := 1; i < len(runes)-1; i++ {
		masked[i] = '*'
	}

	return string(masked)
}

// maskIDNumber 脱敏身份证号码
func (s *IdentityVerificationService) maskIDNumber(idNumber string) string {
	if len(idNumber) != 18 {
		return strings.Repeat("*", len(idNumber))
	}

	// 保留前4位和后4位，中间用*替换
	return idNumber[:4] + strings.Repeat("*", 10) + idNumber[14:]
}

// VerifyIdentity 审核实名认证
func (s *IdentityVerificationService) VerifyIdentity(ctx context.Context, cmd *VerifyIdentityCommand) error {
	s.logger.Info("Starting verification review",
		logging.NewField("verification_id", cmd.VerificationID),
		logging.NewField("verifier_id", cmd.VerifierID),
		logging.NewField("action", cmd.Action))

	// 1. 验证输入参数
	if err := s.validateVerifyCommand(cmd); err != nil {
		s.logger.Error("Invalid verify command",
			logging.NewField("error", err),
			logging.NewField("verification_id", cmd.VerificationID))
		return err
	}

	// 2. 查找认证记录
	verification, err := s.repo.FindByID(ctx, cmd.VerificationID)
	if err != nil {
		s.logger.Error("Failed to find verification",
			logging.NewField("error", err),
			logging.NewField("verification_id", cmd.VerificationID))
		return NewInfrastructureError("failed to find verification", err)
	}

	if verification == nil {
		s.logger.Warn("Verification not found",
			logging.NewField("verification_id", cmd.VerificationID))
		return NewBusinessRuleError("verification not found", ErrVerificationNotFound)
	}

	// 3. 检查认证状态
	if !verification.IsPending() {
		s.logger.Warn("Verification is not pending",
			logging.NewField("verification_id", cmd.VerificationID),
			logging.NewField("status", verification.Status().String()))
		return NewBusinessRuleError("verification is not in pending status", ErrVerificationNotPending)
	}

	// 4. 执行审核操作
	switch cmd.Action {
	case "approve":
		err = verification.Verify(cmd.VerifierID, cmd.IPAddress, cmd.UserAgent)
	case "reject":
		if cmd.Reason == "" {
			return NewValidationError("rejection reason is required", "")
		}
		err = verification.Reject(cmd.VerifierID, cmd.Reason, cmd.IPAddress, cmd.UserAgent)
	default:
		return NewValidationError("invalid action", "action must be 'approve' or 'reject'")
	}

	if err != nil {
		s.logger.Error("Failed to execute verification action",
			logging.NewField("error", err),
			logging.NewField("verification_id", cmd.VerificationID),
			logging.NewField("action", cmd.Action))
		return NewBusinessRuleError("failed to execute verification action", err)
	}

	// 5. 保存更新
	if err := s.repo.Save(ctx, verification); err != nil {
		s.logger.Error("Failed to save verification",
			logging.NewField("error", err),
			logging.NewField("verification_id", cmd.VerificationID))
		return NewInfrastructureError("failed to save verification", err)
	}

	// 6. 更新缓存
	if err := s.statusCache.SetVerificationStatus(ctx, verification.UserID(), verification.IsVerified(), 15*time.Minute); err != nil {
		s.logger.Warn("Failed to update verification status cache",
			logging.NewField("error", err),
			logging.NewField("user_id", verification.UserID()))
		// 不返回错误，因为核心业务已完成
	}

	// 7. 发布领域事件
	if err := s.publishDomainEvents(ctx, verification); err != nil {
		s.logger.Error("Failed to publish domain events",
			logging.NewField("error", err),
			logging.NewField("verification_id", verification.ID()))
		// 不返回错误，因为核心业务已完成
	}

	s.logger.Info("Verification review completed",
		logging.NewField("verification_id", cmd.VerificationID),
		logging.NewField("action", cmd.Action),
		logging.NewField("status", verification.Status().String()))

	return nil
}

// BatchVerifyIdentities 批量审核实名认证
func (s *IdentityVerificationService) BatchVerifyIdentities(ctx context.Context, cmd *BatchVerifyCommand) (*BatchVerifyResponse, error) {
	s.logger.Info("Starting batch verification review",
		logging.NewField("count", len(cmd.VerificationIDs)),
		logging.NewField("verifier_id", cmd.VerifierID),
		logging.NewField("action", cmd.Action))

	// 1. 验证输入参数
	if err := s.validateBatchVerifyCommand(cmd); err != nil {
		s.logger.Error("Invalid batch verify command",
			logging.NewField("error", err))
		return nil, err
	}

	response := &BatchVerifyResponse{
		ProcessedCount: len(cmd.VerificationIDs),
		SuccessCount:   0,
		FailedCount:    0,
		FailedIDs:      make([]string, 0),
	}

	// 2. 逐个处理认证记录
	for _, verificationID := range cmd.VerificationIDs {
		verifyCmd := &VerifyIdentityCommand{
			VerificationID: verificationID,
			VerifierID:     cmd.VerifierID,
			Action:         cmd.Action,
			Reason:         cmd.Reason,
			IPAddress:      cmd.IPAddress,
			UserAgent:      cmd.UserAgent,
			RequestID:      cmd.RequestID,
			ProcessedAt:    cmd.ProcessedAt,
		}

		if err := s.VerifyIdentity(ctx, verifyCmd); err != nil {
			s.logger.Error("Failed to verify identity in batch",
				logging.NewField("error", err),
				logging.NewField("verification_id", verificationID))
			response.FailedCount++
			response.FailedIDs = append(response.FailedIDs, verificationID)
		} else {
			response.SuccessCount++
		}
	}

	// 3. 设置响应消息
	if response.FailedCount == 0 {
		response.Message = fmt.Sprintf("成功处理 %d 条认证记录", response.SuccessCount)
	} else if response.SuccessCount == 0 {
		response.Message = fmt.Sprintf("处理失败，%d 条记录未能处理", response.FailedCount)
	} else {
		response.Message = fmt.Sprintf("部分成功：%d 条成功，%d 条失败", response.SuccessCount, response.FailedCount)
	}

	s.logger.Info("Batch verification review completed",
		logging.NewField("success_count", response.SuccessCount),
		logging.NewField("failed_count", response.FailedCount))

	return response, nil
}

// GetPendingVerifications 获取待审核认证列表
func (s *IdentityVerificationService) GetPendingVerifications(ctx context.Context, query *GetPendingVerificationsQuery) (*PendingVerificationsResponse, error) {
	s.logger.Info("Getting pending verifications",
		logging.NewField("offset", query.Offset),
		logging.NewField("limit", query.Limit))

	// 1. 验证参数
	if query.Limit <= 0 || query.Limit > 100 {
		query.Limit = 20 // 默认限制
	}

	if query.Offset < 0 {
		query.Offset = 0
	}

	// 2. 查询待审核记录
	verifications, err := s.repo.FindPendingVerifications(ctx, query.Offset, query.Limit)
	if err != nil {
		s.logger.Error("Failed to find pending verifications",
			logging.NewField("error", err))
		return nil, NewInfrastructureError("failed to find pending verifications", err)
	}

	// 3. 统计总数
	total, err := s.repo.CountPendingVerifications(ctx)
	if err != nil {
		s.logger.Error("Failed to count pending verifications",
			logging.NewField("error", err))
		return nil, NewInfrastructureError("failed to count pending verifications", err)
	}

	// 4. 转换为响应格式
	items := make([]*VerificationListItem, len(verifications))
	for i, verification := range verifications {
		// 解密数据用于脱敏显示
		maskedRealName, maskedIDNumber := s.getMaskedDataForDisplay(ctx, verification)

		items[i] = &VerificationListItem{
			VerificationID:  verification.ID(),
			UserID:          verification.UserID(),
			Status:          verification.Status().String(),
			SubmittedAt:     verification.SubmittedAt(),
			VerifiedAt:      verification.VerifiedAt(),
			RejectedAt:      verification.RejectedAt(),
			RejectionReason: verification.RejectionReason(),
			MaskedRealName:  maskedRealName,
			MaskedIDNumber:  maskedIDNumber,
		}
	}

	response := &PendingVerificationsResponse{
		Items:   items,
		Total:   total,
		Offset:  query.Offset,
		Limit:   query.Limit,
		HasMore: int64(query.Offset+query.Limit) < total,
	}

	s.logger.Info("Retrieved pending verifications",
		logging.NewField("count", len(items)),
		logging.NewField("total", total))

	return response, nil
}

// SearchVerificationsByName 根据姓名搜索认证记录
func (s *IdentityVerificationService) SearchVerificationsByName(ctx context.Context, query *SearchVerificationsByNameQuery) (*PendingVerificationsResponse, error) {
	s.logger.Info("Searching verifications by name",
		logging.NewField("real_name", query.RealName),
		logging.NewField("offset", query.Offset),
		logging.NewField("limit", query.Limit))

	// 1. 验证参数
	if query.RealName == "" {
		return nil, NewValidationError("real name cannot be empty", "")
	}

	if query.Limit <= 0 || query.Limit > 100 {
		query.Limit = 20
	}

	if query.Offset < 0 {
		query.Offset = 0
	}

	// 2. 生成姓名哈希值用于搜索
	hashedRealName := domain.HashString(strings.TrimSpace(query.RealName))

	// 3. 根据哈希值搜索
	verifications, err := s.repo.FindByHashedRealName(ctx, hashedRealName, query.Offset, query.Limit)
	if err != nil {
		s.logger.Error("Failed to search verifications by name",
			logging.NewField("error", err),
			logging.NewField("real_name", query.RealName))
		return nil, NewInfrastructureError("failed to search verifications", err)
	}

	// 4. 转换为响应格式
	items := make([]*VerificationListItem, len(verifications))
	for i, verification := range verifications {
		maskedRealName, maskedIDNumber := s.getMaskedDataForDisplay(ctx, verification)

		items[i] = &VerificationListItem{
			VerificationID:  verification.ID(),
			UserID:          verification.UserID(),
			Status:          verification.Status().String(),
			SubmittedAt:     verification.SubmittedAt(),
			VerifiedAt:      verification.VerifiedAt(),
			RejectedAt:      verification.RejectedAt(),
			RejectionReason: verification.RejectionReason(),
			MaskedRealName:  maskedRealName,
			MaskedIDNumber:  maskedIDNumber,
		}
	}

	response := &PendingVerificationsResponse{
		Items:   items,
		Total:   int64(len(items)), // 搜索结果不提供总数统计
		Offset:  query.Offset,
		Limit:   query.Limit,
		HasMore: len(items) == query.Limit, // 如果返回的数量等于限制，可能还有更多
	}

	s.logger.Info("Search completed",
		logging.NewField("real_name", query.RealName),
		logging.NewField("count", len(items)))

	return response, nil
}

// validateVerifyCommand 验证审核命令
func (s *IdentityVerificationService) validateVerifyCommand(cmd *VerifyIdentityCommand) error {
	if cmd.VerificationID == "" {
		return NewValidationError("verification ID cannot be empty", "")
	}

	if cmd.VerifierID == "" {
		return NewValidationError("verifier ID cannot be empty", "")
	}

	if cmd.Action != "approve" && cmd.Action != "reject" {
		return NewValidationError("invalid action", "action must be 'approve' or 'reject'")
	}

	if cmd.Action == "reject" && cmd.Reason == "" {
		return NewValidationError("rejection reason is required when rejecting", "")
	}

	return nil
}

// validateBatchVerifyCommand 验证批量审核命令
func (s *IdentityVerificationService) validateBatchVerifyCommand(cmd *BatchVerifyCommand) error {
	if len(cmd.VerificationIDs) == 0 {
		return NewValidationError("verification IDs cannot be empty", "")
	}

	if len(cmd.VerificationIDs) > 50 {
		return NewValidationError("too many verifications in batch", "maximum 50 verifications allowed")
	}

	if cmd.VerifierID == "" {
		return NewValidationError("verifier ID cannot be empty", "")
	}

	if cmd.Action != "approve" && cmd.Action != "reject" {
		return NewValidationError("invalid action", "action must be 'approve' or 'reject'")
	}

	if cmd.Action == "reject" && cmd.Reason == "" {
		return NewValidationError("rejection reason is required when rejecting", "")
	}

	return nil
}

// getMaskedDataForDisplay 获取用于显示的脱敏数据
func (s *IdentityVerificationService) getMaskedDataForDisplay(ctx context.Context, verification *domain.IdentityVerification) (string, string) {
	verificationData := verification.VerificationData()
	if verificationData == nil {
		return "", ""
	}

	// 尝试解密数据进行脱敏
	realName, err := s.encryptionSvc.DecryptData(ctx, verificationData.EncryptedRealName(), verificationData.EncryptionKeyVersion())
	if err != nil {
		s.logger.Warn("Failed to decrypt real name for display",
			logging.NewField("error", err),
			logging.NewField("verification_id", verification.ID()))
		realName = "解密失败"
	}

	idNumber, err := s.encryptionSvc.DecryptData(ctx, verificationData.EncryptedIDNumber(), verificationData.EncryptionKeyVersion())
	if err != nil {
		s.logger.Warn("Failed to decrypt ID number for display",
			logging.NewField("error", err),
			logging.NewField("verification_id", verification.ID()))
		idNumber = "解密失败"
	}

	return s.maskSensitiveData(realName, idNumber)
}
