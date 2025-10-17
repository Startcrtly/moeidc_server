package application

import (
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/shared/infrastructure/cache"
	"moeserver/shared/infrastructure/events"
	"moeserver/shared/infrastructure/logging"

	"github.com/redis/go-redis/v9"
)

// ServiceFactory 应用服务工厂
type ServiceFactory struct {
	repo           domain.IdentityVerificationRepository
	auditRepo      domain.AuditLogRepository
	encryptionSvc  domain.EncryptionService
	eventBus       events.EventBus
	logger         logging.Logger
	l1Cache        *cache.MemoryCache
	l2Cache        *redis.Client
	cacheKeyPrefix string
}

// NewServiceFactory 创建应用服务工厂
func NewServiceFactory(
	repo domain.IdentityVerificationRepository,
	auditRepo domain.AuditLogRepository,
	encryptionSvc domain.EncryptionService,
	eventBus events.EventBus,
	logger logging.Logger,
	l1Cache *cache.MemoryCache,
	l2Cache *redis.Client,
	cacheKeyPrefix string,
) *ServiceFactory {
	return &ServiceFactory{
		repo:           repo,
		auditRepo:      auditRepo,
		encryptionSvc:  encryptionSvc,
		eventBus:       eventBus,
		logger:         logger,
		l1Cache:        l1Cache,
		l2Cache:        l2Cache,
		cacheKeyPrefix: cacheKeyPrefix,
	}
}

// CreateIdentityVerificationService 创建实名认证应用服务
func (f *ServiceFactory) CreateIdentityVerificationService() *IdentityVerificationService {
	statusCache := f.createStatusCache()

	return NewIdentityVerificationService(
		f.repo,
		f.auditRepo,
		f.encryptionSvc,
		statusCache,
		f.eventBus,
		f.logger,
	)
}

// CreateVerificationStatusService 创建认证状态查询服务
func (f *ServiceFactory) CreateVerificationStatusService() *VerificationStatusService {
	statusCache := f.createStatusCache()

	return NewVerificationStatusService(
		f.repo,
		statusCache,
		f.eventBus,
		f.logger,
	)
}

// CreateVerificationStatusCache 创建认证状态缓存
func (f *ServiceFactory) CreateVerificationStatusCache() VerificationStatusCache {
	return f.createStatusCache()
}

// createStatusCache 创建状态缓存实例
func (f *ServiceFactory) createStatusCache() VerificationStatusCache {
	return NewMultiLevelVerificationStatusCache(
		f.l1Cache,
		f.l2Cache,
		f.cacheKeyPrefix,
		15*time.Minute, // 默认TTL
	)
}

// ApplicationServices 应用服务集合
type ApplicationServices struct {
	IdentityVerificationService *IdentityVerificationService
	VerificationStatusService   *VerificationStatusService
	VerificationStatusCache     VerificationStatusCache
}

// CreateAllServices 创建所有应用服务
func (f *ServiceFactory) CreateAllServices() *ApplicationServices {
	statusCache := f.createStatusCache()

	return &ApplicationServices{
		IdentityVerificationService: NewIdentityVerificationService(
			f.repo,
			f.auditRepo,
			f.encryptionSvc,
			statusCache,
			f.eventBus,
			f.logger,
		),
		VerificationStatusService: NewVerificationStatusService(
			f.repo,
			statusCache,
			f.eventBus,
			f.logger,
		),
		VerificationStatusCache: statusCache,
	}
}
