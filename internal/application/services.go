package application

import (
	"time"

	"moeserver/internal/infrastructure/logging"
)

// ApplicationService 应用服务接口
type ApplicationService interface {
	// 基础方法
}

// JWTService JWT服务接口
type JWTService interface {
	GenerateToken(userID string, username string, email string, roles []string, permissions []string, isActive bool, expiresAt time.Time) (string, error)
	ValidateToken(tokenString string) (*JWTClaims, error)
	RefreshToken(tokenString string) (string, error)
}

// BaseApplicationService 基础应用服务
type BaseApplicationService struct {
	logger    logging.Logger
	validator *ValidationHelper
}

// NewBaseApplicationService 创建基础应用服务
func NewBaseApplicationService(logger logging.Logger) *BaseApplicationService {
	return &BaseApplicationService{
		logger:    logger,
		validator: NewValidationHelper(),
	}
}

// LogInfo 记录信息日志
func (s *BaseApplicationService) LogInfo(msg string, fields ...logging.Field) {
	if s.logger != nil {
		s.logger.Info(msg, fields...)
	}
}

// LogError 记录错误日志
func (s *BaseApplicationService) LogError(msg string, fields ...logging.Field) {
	if s.logger != nil {
		s.logger.Error(msg, fields...)
	}
}

// ValidateRequest 验证请求
func (s *BaseApplicationService) ValidateRequest(request interface{}) error {
	if s.validator != nil {
		return s.validator.ValidateStruct(request)
	}
	return nil
}
