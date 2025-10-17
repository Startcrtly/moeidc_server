package application

import (
	"context"

	"moeserver/internal/contexts/identity_verification/domain"
)

// IdentityVerificationApplicationService 实名认证应用服务接口
type IdentityVerificationApplicationService interface {
	// 认证提交相关
	SubmitVerification(ctx context.Context, cmd *SubmitVerificationCommand) (*SubmitVerificationResponse, error)

	// 认证审核相关
	VerifyIdentity(ctx context.Context, cmd *VerifyIdentityCommand) error
	BatchVerifyIdentities(ctx context.Context, cmd *BatchVerifyCommand) (*BatchVerifyResponse, error)
	GetPendingVerifications(ctx context.Context, query *GetPendingVerificationsQuery) (*PendingVerificationsResponse, error)
	SearchVerificationsByName(ctx context.Context, query *SearchVerificationsByNameQuery) (*PendingVerificationsResponse, error)

	// 认证状态查询相关
	IsUserVerified(ctx context.Context, userID string) (bool, error)
	GetVerificationStatus(ctx context.Context, query *GetVerificationStatusQuery) (*VerificationStatusResponse, error)
}

// VerificationStatusApplicationService 认证状态应用服务接口
type VerificationStatusApplicationService interface {
	// 快速状态查询
	IsUserVerified(ctx context.Context, userID string) (bool, error)
	BatchIsUserVerified(ctx context.Context, userIDs []string) (map[string]bool, error)

	// 详细状态查询
	GetVerificationStatusWithDetails(ctx context.Context, userID string) (*VerificationStatusResponse, error)

	// 缓存管理
	RefreshVerificationStatusCache(ctx context.Context, userID string) error
	BatchRefreshVerificationStatusCache(ctx context.Context, userIDs []string) error
	GetCacheStats() CacheStats

	// 事件处理
	HandleVerificationStatusChanged(ctx context.Context, userID string, newStatus domain.VerificationStatus) error
}

// VerificationManagementService 认证管理服务（组合接口）
type VerificationManagementService interface {
	IdentityVerificationApplicationService
	VerificationStatusApplicationService
}

// ApplicationServiceProvider 应用服务提供者
type ApplicationServiceProvider interface {
	// 获取实名认证应用服务
	GetIdentityVerificationService() IdentityVerificationApplicationService

	// 获取认证状态应用服务
	GetVerificationStatusService() VerificationStatusApplicationService

	// 获取认证状态缓存
	GetVerificationStatusCache() VerificationStatusCache

	// 获取事件处理器
	GetVerificationEventHandler() *VerificationEventHandler
}

// CompositeVerificationService 复合认证服务实现
type CompositeVerificationService struct {
	identityService *IdentityVerificationService
	statusService   *VerificationStatusService
}

// NewCompositeVerificationService 创建复合认证服务
func NewCompositeVerificationService(
	identityService *IdentityVerificationService,
	statusService *VerificationStatusService,
) *CompositeVerificationService {
	return &CompositeVerificationService{
		identityService: identityService,
		statusService:   statusService,
	}
}

// 实现 IdentityVerificationApplicationService 接口
func (s *CompositeVerificationService) SubmitVerification(ctx context.Context, cmd *SubmitVerificationCommand) (*SubmitVerificationResponse, error) {
	return s.identityService.SubmitVerification(ctx, cmd)
}

func (s *CompositeVerificationService) VerifyIdentity(ctx context.Context, cmd *VerifyIdentityCommand) error {
	return s.identityService.VerifyIdentity(ctx, cmd)
}

func (s *CompositeVerificationService) BatchVerifyIdentities(ctx context.Context, cmd *BatchVerifyCommand) (*BatchVerifyResponse, error) {
	return s.identityService.BatchVerifyIdentities(ctx, cmd)
}

func (s *CompositeVerificationService) GetPendingVerifications(ctx context.Context, query *GetPendingVerificationsQuery) (*PendingVerificationsResponse, error) {
	return s.identityService.GetPendingVerifications(ctx, query)
}

func (s *CompositeVerificationService) SearchVerificationsByName(ctx context.Context, query *SearchVerificationsByNameQuery) (*PendingVerificationsResponse, error) {
	return s.identityService.SearchVerificationsByName(ctx, query)
}

func (s *CompositeVerificationService) GetVerificationStatus(ctx context.Context, query *GetVerificationStatusQuery) (*VerificationStatusResponse, error) {
	return s.identityService.GetVerificationStatus(ctx, query)
}

// 实现 VerificationStatusApplicationService 接口
func (s *CompositeVerificationService) IsUserVerified(ctx context.Context, userID string) (bool, error) {
	return s.statusService.IsUserVerified(ctx, userID)
}

func (s *CompositeVerificationService) BatchIsUserVerified(ctx context.Context, userIDs []string) (map[string]bool, error) {
	return s.statusService.BatchIsUserVerified(ctx, userIDs)
}

func (s *CompositeVerificationService) GetVerificationStatusWithDetails(ctx context.Context, userID string) (*VerificationStatusResponse, error) {
	return s.statusService.GetVerificationStatusWithDetails(ctx, userID)
}

func (s *CompositeVerificationService) RefreshVerificationStatusCache(ctx context.Context, userID string) error {
	return s.statusService.RefreshVerificationStatusCache(ctx, userID)
}

func (s *CompositeVerificationService) BatchRefreshVerificationStatusCache(ctx context.Context, userIDs []string) error {
	return s.statusService.BatchRefreshVerificationStatusCache(ctx, userIDs)
}

func (s *CompositeVerificationService) GetCacheStats() CacheStats {
	return s.statusService.GetCacheStats()
}

func (s *CompositeVerificationService) HandleVerificationStatusChanged(ctx context.Context, userID string, newStatus domain.VerificationStatus) error {
	return s.statusService.HandleVerificationStatusChanged(ctx, userID, newStatus)
}

// DefaultApplicationServiceProvider 默认应用服务提供者实现
type DefaultApplicationServiceProvider struct {
	services     *ApplicationServices
	eventHandler *VerificationEventHandler
}

// NewDefaultApplicationServiceProvider 创建默认应用服务提供者
func NewDefaultApplicationServiceProvider(
	services *ApplicationServices,
	eventHandler *VerificationEventHandler,
) *DefaultApplicationServiceProvider {
	return &DefaultApplicationServiceProvider{
		services:     services,
		eventHandler: eventHandler,
	}
}

func (p *DefaultApplicationServiceProvider) GetIdentityVerificationService() IdentityVerificationApplicationService {
	return p.services.IdentityVerificationService
}

func (p *DefaultApplicationServiceProvider) GetVerificationStatusService() VerificationStatusApplicationService {
	return p.services.VerificationStatusService
}

func (p *DefaultApplicationServiceProvider) GetVerificationStatusCache() VerificationStatusCache {
	return p.services.VerificationStatusCache
}

func (p *DefaultApplicationServiceProvider) GetVerificationEventHandler() *VerificationEventHandler {
	return p.eventHandler
}
