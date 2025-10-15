package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"moeserver/internal/domain"
	"moeserver/internal/infrastructure/logging"
	"moeserver/internal/infrastructure/persistence"

	"golang.org/x/crypto/bcrypt"
)

// AuthService 认证服务
type AuthService struct {
	*BaseApplicationService
	userRepo             domain.UserRepository
	sessionRepo          domain.SessionRepository
	jwtService           JWTService
	uow                  persistence.UnitOfWork
	authorizationService AuthorizationService
	userRoleService      UserRoleService
	rbacRepo             domain.RBACRepository  // 添加RBAC仓库依赖
	cacheRepo            persistence.RBACCache  // 添加缓存仓库依赖
}

// NewAuthService 创建认证服务
func NewAuthService(
	logger logging.Logger,
	userRepo domain.UserRepository,
	sessionRepo domain.SessionRepository,
	jwtService JWTService,
	uow persistence.UnitOfWork,
	authorizationService AuthorizationService,
	userRoleService UserRoleService,
	rbacRepo domain.RBACRepository,  // 添加RBAC仓库参数
	cacheRepo persistence.RBACCache,  // 添加缓存仓库参数
) *AuthService {
	return &AuthService{
		BaseApplicationService: NewBaseApplicationService(logger),
		userRepo:               userRepo,
		sessionRepo:            sessionRepo,
		jwtService:             jwtService,
		uow:                    uow,
		authorizationService:   authorizationService,
		userRoleService:        userRoleService,
		rbacRepo:               rbacRepo,  // 初始化RBAC仓库
		cacheRepo:              cacheRepo, // 初始化缓存仓库
	}
}

// Login 用户登录
func (s *AuthService) Login(ctx context.Context, request *LoginRequest) (*LoginResponse, error) {
	s.LogInfo("用户登录尝试",
		logging.NewField("username", request.Username),
		logging.NewField("client_ip", request.ClientIP))

	// 验证请求
	if err := s.ValidateRequest(request); err != nil {
		return nil, domain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return nil, fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			err := s.uow.Rollback(ctx)
			if err != nil {
				s.LogError("工作单元回滚失败", logging.NewField("error", err.Error()))
				return
			}
			panic(r)
		}
	}()

	// 查找用户
	user, err := s.findUserByUsernameOrEmail(ctx, request.Username)
	if err != nil {
		s.uow.Rollback(ctx)
		s.LogError("用户未找到",
			logging.NewField("username", request.Username),
			logging.NewField("error", err.Error()))
		return nil, domain.NewUnauthorizedError("用户名或密码错误")
	}

	// 验证密码
	if err = s.verifyPassword(request.Password, user.PasswordHash()); err != nil {
		if rollbackErr := s.uow.Rollback(ctx); rollbackErr != nil {
			return nil, rollbackErr
		}
		s.LogError("密码验证失败",
			logging.NewField("user_id", user.ID()),
			logging.NewField("username", user.Username()))
		return nil, domain.NewUnauthorizedError("用户名或密码错误")
	}

	// 检查用户是否激活
	if !user.IsActive() {
		s.uow.Rollback(ctx)
		s.LogError("非激活用户尝试登录",
			logging.NewField("user_id", user.ID()),
			logging.NewField("username", user.Username()))
		return nil, domain.NewForbiddenError("用户账户已被禁用")
	}

	// 生成JWT令牌
	expiresAt := time.Now().Add(24 * time.Hour) // 24小时过期
	
	// 从RBAC系统获取用户权限
	permissions, err := s.authorizationService.GetUserPermissions(ctx, user.ID())
	if err != nil {
		s.LogError("获取用户权限失败",
			logging.NewField("user_id", user.ID()),
			logging.NewField("error", err.Error()))
		// 如果获取权限失败，使用空权限列表，但记录错误
		permissions = []string{}
	}
	
	jwtToken, err := s.jwtService.GenerateToken(user.ID(), user.Username(), user.Email().Value(), user.Roles(), permissions, user.IsActive(), expiresAt)
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("生成JWT令牌失败: %w", err)
	}

	// 生成会话ID
	sessionID, err := s.generateSessionID()
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("生成会话ID失败: %w", err)
	}

	// 创建客户端信息
	clientInfo := &domain.ClientInfo{
		IPAddress: request.ClientIP,
		UserAgent: request.UserAgent,
		DeviceID:  request.DeviceID,
	}

	// 创建会话
	session, err := domain.NewSession(sessionID, user.ID(), jwtToken, "", expiresAt, clientInfo)
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("创建会话失败: %w", err)
	}

	// 保存会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("保存会话失败: %w", err)
	}

	// 记录用户登录
	user.RecordLogin()
	if err := s.userRepo.Save(ctx, user); err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("更新用户信息失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	s.LogInfo("用户登录成功",
		logging.NewField("user_id", user.ID()),
		logging.NewField("username", user.Username()),
		logging.NewField("session_id", sessionID))

	return &LoginResponse{
		SessionID: sessionID,
		User: &UserDTO{
			ID:       user.ID(),
			Username: user.Username(),
			Email:    user.Email().Value(),
			Roles:    user.Roles(),
			IsActive: user.IsActive(),
		},
		ExpiresAt: expiresAt,
	}, nil
}

// Logout 用户登出
func (s *AuthService) Logout(ctx context.Context, sessionID string) error {
	s.LogInfo("用户登出",
		logging.NewField("session_id", sessionID))

	if sessionID == "" {
		return domain.NewValidationError("会话ID不能为空")
	}

	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			s.uow.Rollback(ctx)
			panic(r)
		}
	}()

	// 查找会话
	session, err := s.sessionRepo.FindBySessionID(sessionID)
	if err != nil {
		s.uow.Rollback(ctx)
		return domain.NewNotFoundError(fmt.Sprintf("会话未找到: %v", err))
	}

	// 将JWT token添加到黑名单
	if err := s.AddTokenToBlacklist(ctx, session.JWTToken(), time.Until(session.ExpiresAt())); err != nil {
		s.LogInfo("将令牌添加到黑名单失败",
			logging.NewField("error", err.Error()),
			logging.NewField("user_id", session.UserID()))
		// 不因黑名单添加失败而中断登出流程
	}

	// 使会话失效
	if err := session.Invalidate(); err != nil {
		s.uow.Rollback(ctx)
		return fmt.Errorf("使会话失效失败: %w", err)
	}

	// 保存会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		s.uow.Rollback(ctx)
		return fmt.Errorf("保存会话失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return fmt.Errorf("提交工作单元失败: %w", err)
	}

	s.LogInfo("用户登出成功",
		logging.NewField("session_id", sessionID),
		logging.NewField("user_id", session.UserID()))

	return nil
}

// ValidateSession 验证会话
func (s *AuthService) ValidateSession(ctx context.Context, sessionID string) (*SessionInfo, error) {
	if sessionID == "" {
		return nil, domain.NewUnauthorizedError("会话ID不能为空")
	}

	// 查找会话
	session, err := s.sessionRepo.FindBySessionID(sessionID)
	if err != nil {
		return nil, domain.NewUnauthorizedError("无效的会话")
	}

	// 检查会话是否有效
	if !session.IsValid() {
		return nil, domain.NewUnauthorizedError("会话已过期或无效")
	}

	// 验证JWT令牌
	claims, err := s.jwtService.ValidateToken(session.JWTToken())
	if err != nil {
		return nil, domain.NewUnauthorizedError("无效的JWT令牌")
	}

	// 查找用户
	user, err := s.userRepo.FindByID(ctx, session.UserID())
	if err != nil {
		return nil, domain.NewUnauthorizedError("用户未找到")
	}

	// 检查用户是否激活
	if !user.IsActive() {
		return nil, domain.NewForbiddenError("用户账户已被禁用")
	}

	return &SessionInfo{
		SessionID: session.SessionID(),
		User: &UserDTO{
			ID:       user.ID(),
			Username: user.Username(),
			Email:    user.Email().Value(),
			Roles:    user.Roles(),
			IsActive: user.IsActive(),
		},
		JWTToken:  session.JWTToken(),
		ExpiresAt: session.ExpiresAt(),
		Claims:    claims,
	}, nil
}

// RefreshSession 刷新会话
func (s *AuthService) RefreshSession(ctx context.Context, sessionID string) (*SessionInfo, error) {
	s.LogInfo("刷新会话",
		logging.NewField("session_id", sessionID))

	if sessionID == "" {
		return nil, domain.NewValidationError("会话ID不能为空")
	}

	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return nil, fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			s.uow.Rollback(ctx)
			panic(r)
		}
	}()

	// 查找会话
	session, err := s.sessionRepo.FindBySessionID(sessionID)
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, domain.NewUnauthorizedError("无效的会话")
	}

	// 查找用户
	user, err := s.userRepo.FindByID(ctx, session.UserID())
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, domain.NewUnauthorizedError("用户未找到")
	}

	// 生成新的JWT令牌
	newExpiresAt := time.Now().Add(24 * time.Hour)
	
	// 从RBAC系统获取用户权限
	permissions, err := s.authorizationService.GetUserPermissions(ctx, user.ID())
	if err != nil {
		s.LogError("获取用户权限失败",
			logging.NewField("user_id", user.ID()),
			logging.NewField("error", err.Error()))
		// 如果获取权限失败，使用空权限列表，但记录错误
		permissions = []string{}
	}
	
	newJWTToken, err := s.jwtService.GenerateToken(user.ID(), user.Username(), user.Email().Value(), user.Roles(), permissions, user.IsActive(), newExpiresAt)
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("生成新的JWT令牌失败: %w", err)
	}

	// 刷新会话
	if err := session.RefreshJWTToken(newJWTToken, newExpiresAt); err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("刷新会话失败: %w", err)
	}

	// 保存会话
	if err := s.sessionRepo.Save(ctx, session); err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("保存会话失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	s.LogInfo("会话刷新成功",
		logging.NewField("session_id", sessionID),
		logging.NewField("user_id", user.ID()))

	return &SessionInfo{
		SessionID: session.SessionID(),
		User: &UserDTO{
			ID:       user.ID(),
			Username: user.Username(),
			Email:    user.Email().Value(),
			Roles:    user.Roles(),
			IsActive: user.IsActive(),
		},
		JWTToken:  session.JWTToken(),
		ExpiresAt: session.ExpiresAt(),
	}, nil
}

// AddTokenToBlacklist 将JWT token添加到黑名单
func (s *AuthService) AddTokenToBlacklist(ctx context.Context, tokenString string, expiration time.Duration) error {
	// 如果缓存仓库实现了token黑名单功能，则使用它
	if s.cacheRepo != nil {
		return s.cacheRepo.AddTokenToBlacklist(ctx, tokenString, expiration)
	}
	return nil
}

// IsTokenBlacklisted 检查JWT token是否在黑名单中
func (s *AuthService) IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error) {
	// 如果缓存仓库实现了token黑名单功能，则使用它
	if s.cacheRepo != nil {
		return s.cacheRepo.IsTokenBlacklisted(ctx, tokenString)
	}
	return false, nil
}

// Register 用户注册
func (s *AuthService) Register(ctx context.Context, request *RegisterRequest) (*UserDTO, error) {
	s.LogInfo("用户注册尝试",
		logging.NewField("username", request.Username),
		logging.NewField("email", request.Email))

	// 验证请求
	if err := s.ValidateRequest(request); err != nil {
		return nil, domain.NewValidationError(fmt.Sprintf("请求验证失败: %v", err))
	}

	// 开始工作单元
	if err := s.uow.Begin(ctx); err != nil {
		return nil, fmt.Errorf("无法启动工作单元: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			s.uow.Rollback(ctx)
			panic(r)
		}
	}()

	// 检查用户名是否已存在
	if existingUser, _ := s.findUserByUsernameOrEmail(ctx, request.Username); existingUser != nil {
		s.uow.Rollback(ctx)
		return nil, domain.NewAlreadyExistsError("用户名已存在")
	}

	// 检查邮箱是否已存在
	if existingUser, _ := s.findUserByUsernameOrEmail(ctx, request.Email); existingUser != nil {
		s.uow.Rollback(ctx)
		return nil, domain.NewAlreadyExistsError("邮箱已存在")
	}

	// 创建邮箱值对象
	email, err := domain.NewEmail(request.Email)
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, domain.NewValidationError(fmt.Sprintf("无效的邮箱地址: %v", err))
	}

	// 哈希密码
	passwordHash, err := s.hashPassword(request.Password)
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("密码哈希处理失败: %w", err)
	}

	// 创建用户
	user, err := domain.NewUser(request.Username, email, passwordHash)
	if err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("创建用户失败: %w", err)
	}

	// 保存用户
	if err := s.userRepo.Save(ctx, user); err != nil {
		s.uow.Rollback(ctx)
		return nil, fmt.Errorf("保存用户失败: %w", err)
	}

	// 提交工作单元
	if err := s.uow.Commit(ctx); err != nil {
		return nil, fmt.Errorf("提交工作单元失败: %w", err)
	}

	// 为新注册用户分配"User (普通用户)"角色
	if err := s.assignDefaultRoleToUser(ctx, user); err != nil {
		s.LogError("为用户分配默认角色失败",
			logging.NewField("user_id", user.ID()),
			logging.NewField("error", err.Error()))
		// 注意：这里我们记录错误但不中断注册流程
		// 用户仍然可以注册成功，只是没有默认角色
	}

	s.LogInfo("用户注册成功",
		logging.NewField("user_id", user.ID()),
		logging.NewField("username", user.Username()))

	return &UserDTO{
		ID:       user.ID(),
		Username: user.Username(),
		Email:    user.Email().Value(),
		Roles:    user.Roles(),
		IsActive: user.IsActive(),
	}, nil
}

// assignDefaultRoleToUser 为用户分配默认角色
func (s *AuthService) assignDefaultRoleToUser(ctx context.Context, user *domain.User) error {
	// 查找"User (普通用户)"角色
	normalUserRole, err := s.findRoleByName(ctx, "User (普通用户)")
	if err != nil {
		return fmt.Errorf("failed to find default role: %w", err)
	}

	// 构造分配角色请求
	assignReq := &AssignRoleRequest{
		UserID:     user.ID(),
		RoleID:     normalUserRole.RoleID().Value(),
		AssignedBy: user.ID(), // 用户自己分配给自己（系统注册）
	}

	// 分配角色
	if err := s.userRoleService.AssignRole(ctx, assignReq); err != nil {
		return fmt.Errorf("failed to assign role to user: %w", err)
	}

	return nil
}

// findRoleByName 根据名称查找角色
func (s *AuthService) findRoleByName(ctx context.Context, roleName string) (*domain.Role, error) {
	// 使用RBAC仓库根据名称查找角色
	role, err := s.rbacRepo.FindRoleByName(ctx, roleName)
	if err != nil {
		return nil, fmt.Errorf("failed to find role by name %s: %w", roleName, err)
	}
	return role, nil
}

// 私有方法

// findUserByUsernameOrEmail 根据用户名或邮箱查找用户
func (s *AuthService) findUserByUsernameOrEmail(ctx context.Context, usernameOrEmail string) (*domain.User, error) {
	// 首先尝试按用户名查找
	user, err := s.userRepo.FindByUsername(ctx, usernameOrEmail)
	if err == nil {
		return user, nil
	}

	// 如果按用户名找不到，尝试按邮箱查找
	user, err = s.userRepo.FindByEmail(ctx, usernameOrEmail)
	if err == nil {
		return user, nil
	}

	// 都找不到，返回未找到错误
	return nil, domain.NewNotFoundError("user")
}

// verifyPassword 验证密码
func (s *AuthService) verifyPassword(password, hash string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// hashPassword 哈希密码
func (s *AuthService) hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// generateSessionID 生成会话ID
func (s *AuthService) generateSessionID() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
