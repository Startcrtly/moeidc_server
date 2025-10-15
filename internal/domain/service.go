package domain

import (
	"context"
	"fmt"
)

// DomainService 领域服务接口
// 这是一个标记接口，用于识别领域服务
type DomainService interface {
	// 标记接口，用于识别领域服务
}

// BaseDomainService 领域服务基类
type BaseDomainService struct {
	// 可以包含通用的领域服务功能
}

// NewBaseDomainService 创建新的基础领域服务
func NewBaseDomainService() *BaseDomainService {
	return &BaseDomainService{}
}

// DomainServiceRegistry 领域服务注册表
type DomainServiceRegistry struct {
	services map[string]DomainService
}

// NewDomainServiceRegistry 创建领域服务注册表
func NewDomainServiceRegistry() *DomainServiceRegistry {
	return &DomainServiceRegistry{
		services: make(map[string]DomainService),
	}
}

// Register 注册领域服务
func (r *DomainServiceRegistry) Register(name string, service DomainService) {
	r.services[name] = service
}

// Get 获取领域服务
func (r *DomainServiceRegistry) Get(name string) (DomainService, error) {
	service, exists := r.services[name]
	if !exists {
		return nil, fmt.Errorf("domain service '%s' not found", name)
	}
	return service, nil
}

// GetAll 获取所有领域服务
func (r *DomainServiceRegistry) GetAll() map[string]DomainService {
	return r.services
}

// 示例领域服务实现

// UserDomainService 用户领域服务
type UserDomainService struct {
	*BaseDomainService
	userRepo Repository[*User] // 假设的用户仓储
}

// NewUserDomainService 创建用户领域服务
func NewUserDomainService(userRepo Repository[*User]) *UserDomainService {
	return &UserDomainService{
		BaseDomainService: NewBaseDomainService(),
		userRepo:          userRepo,
	}
}

// IsEmailUnique 检查邮箱是否唯一
func (s *UserDomainService) IsEmailUnique(ctx context.Context, email *Email) (bool, error) {
	// 这里应该调用仓储来检查邮箱唯一性
	// 这是一个示例实现
	return true, nil
}

// CanUserPerformAction 检查用户是否可以执行某个操作
func (s *UserDomainService) CanUserPerformAction(ctx context.Context, user *User, action string) (bool, error) {
	// 这里包含复杂的业务逻辑来判断用户权限
	// 这是一个示例实现
	if user == nil {
		return false, fmt.Errorf("user cannot be nil")
	}

	// 示例：检查用户状态
	if user.IsDeleted() {
		return false, fmt.Errorf("deleted user cannot perform actions")
	}

	return true, nil
}

func (u *User) IsDeleted() bool {
	return u.BaseAggregateRoot.IsDeleted()
}

// OrderDomainService 订单领域服务
type OrderDomainService struct {
	*BaseDomainService
}

// NewOrderDomainService 创建订单领域服务
func NewOrderDomainService() *OrderDomainService {
	return &OrderDomainService{
		BaseDomainService: NewBaseDomainService(),
	}
}
