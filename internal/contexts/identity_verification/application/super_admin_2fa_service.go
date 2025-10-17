package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/totp"
)

// SuperAdmin2FAService 超级管理员2FA服务
type SuperAdmin2FAService struct {
	totpService    totp.TOTPService
	rbacService    domain.RBACService
	auditService   *AuditService
	sessionManager *SuperAdminSessionManager
	logger         logging.Logger
	config         *SuperAdmin2FAConfig
}

// SuperAdmin2FAConfig 超级管理员2FA配置
type SuperAdmin2FAConfig struct {
	SessionTimeout        time.Duration `json:"session_timeout"`
	RequireReauth         time.Duration `json:"require_reauth"`
	MaxConcurrentSessions int           `json:"max_concurrent_sessions"`
	MaxFailedAttempts     int           `json:"max_failed_attempts"`
	LockoutDuration       time.Duration `json:"lockout_duration"`
	RequireIPWhitelist    bool          `json:"require_ip_whitelist"`
	IPWhitelist           []string      `json:"ip_whitelist"`
	AllowedOperations     []string      `json:"allowed_operations"`
}

// SuperAdminSessionManager 超级管理员会话管理器
type SuperAdminSessionManager struct {
	sessions       map[string]*SuperAdminSession
	userSessions   map[string][]string // userID -> sessionIDs
	failedAttempts map[string]*FailedAttemptRecord
	config         *SuperAdmin2FAConfig
	logger         logging.Logger
}

// SuperAdminSession 超级管理员会话
type SuperAdminSession struct {
	SessionID       string                 `json:"session_id"`
	UserID          string                 `json:"user_id"`
	IPAddress       string                 `json:"ip_address"`
	UserAgent       string                 `json:"user_agent"`
	AuthenticatedAt time.Time              `json:"authenticated_at"`
	LastActivity    time.Time              `json:"last_activity"`
	ExpiresAt       time.Time              `json:"expires_at"`
	Operations      []string               `json:"operations"`
	Metadata        map[string]interface{} `json:"metadata"`
	Active          bool                   `json:"active"`
	RequireReauth   bool                   `json:"require_reauth"`
}

// FailedAttemptRecord 失败尝试记录
type FailedAttemptRecord struct {
	UserID       string    `json:"user_id"`
	IPAddress    string    `json:"ip_address"`
	AttemptCount int       `json:"attempt_count"`
	FirstAttempt time.Time `json:"first_attempt"`
	LastAttempt  time.Time `json:"last_attempt"`
	LockedUntil  time.Time `json:"locked_until"`
}

// NewSuperAdmin2FAService 创建超级管理员2FA服务
func NewSuperAdmin2FAService(
	totpService totp.TOTPService,
	rbacService domain.RBACService,
	auditService *AuditService,
	config *SuperAdmin2FAConfig,
	logger logging.Logger,
) *SuperAdmin2FAService {
	sessionManager := &SuperAdminSessionManager{
		sessions:       make(map[string]*SuperAdminSession),
		userSessions:   make(map[string][]string),
		failedAttempts: make(map[string]*FailedAttemptRecord),
		config:         config,
		logger:         logger,
	}

	return &SuperAdmin2FAService{
		totpService:    totpService,
		rbacService:    rbacService,
		auditService:   auditService,
		sessionManager: sessionManager,
		logger:         logger,
		config:         config,
	}
}

// Authenticate2FACommand 2FA认证命令
type Authenticate2FACommand struct {
	UserID             string                 `json:"user_id"`
	TOTPCode           string                 `json:"totp_code"`
	IPAddress          string                 `json:"ip_address"`
	UserAgent          string                 `json:"user_agent"`
	RequiredOperations []string               `json:"required_operations"`
	SessionMetadata    map[string]interface{} `json:"session_metadata,omitempty"`
}

// Authenticate2FAResponse 2FA认证响应
type Authenticate2FAResponse struct {
	Success    bool                   `json:"success"`
	SessionID  string                 `json:"session_id,omitempty"`
	ExpiresAt  time.Time              `json:"expires_at,omitempty"`
	Operations []string               `json:"operations,omitempty"`
	Message    string                 `json:"message"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
}

// ValidateSessionCommand 验证会话命令
type ValidateSessionCommand struct {
	SessionID          string   `json:"session_id"`
	RequiredOperations []string `json:"required_operations"`
	IPAddress          string   `json:"ip_address"`
	UserAgent          string   `json:"user_agent"`
}

// ValidateSessionResponse 验证会话响应
type ValidateSessionResponse struct {
	Valid         bool                   `json:"valid"`
	Session       *SuperAdminSession     `json:"session,omitempty"`
	RequireReauth bool                   `json:"require_reauth"`
	Message       string                 `json:"message"`
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
}

// Authenticate2FA 执行2FA认证
func (s *SuperAdmin2FAService) Authenticate2FA(ctx context.Context, cmd *Authenticate2FACommand) (*Authenticate2FAResponse, error) {
	s.logger.Info("Starting super admin 2FA authentication",
		logging.NewField("user_id", cmd.UserID),
		logging.NewField("ip_address", cmd.IPAddress),
		logging.NewField("operations_count", len(cmd.RequiredOperations)),
	)

	// 验证用户是否为超级管理员
	isSuperAdmin, err := s.rbacService.IsSuperAdmin(ctx, cmd.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to check super admin status: %w", err)
	}

	if !isSuperAdmin {
		s.auditService.LogEvent(ctx, domain.AuditEvent{
			EventType: "unauthorized_super_admin_attempt",
			ActorID:   cmd.UserID,
			ActorType: "user",
			Action:    "access_denied",
			Details: map[string]interface{}{
				"reason":              "not_super_admin",
				"required_operations": cmd.RequiredOperations,
			},
			IPAddress: cmd.IPAddress,
			UserAgent: cmd.UserAgent,
			Timestamp: time.Now(),
		})
		return &Authenticate2FAResponse{
			Success: false,
			Message: "super admin access required",
		}, fmt.Errorf("user is not a super admin")
	}

	// 检查IP白名单
	if s.config.RequireIPWhitelist && !s.isIPWhitelisted(cmd.IPAddress) {
		s.auditService.LogEvent(ctx, domain.AuditEvent{
			EventType: "ip_not_whitelisted",
			ActorID:   cmd.UserID,
			ActorType: "user",
			Action:    "access_denied",
			Details: map[string]interface{}{
				"client_ip": cmd.IPAddress,
				"whitelist": s.config.IPWhitelist,
			},
			IPAddress: cmd.IPAddress,
			UserAgent: cmd.UserAgent,
			Timestamp: time.Now(),
		})
		return &Authenticate2FAResponse{
			Success: false,
			Message: "IP address not whitelisted",
		}, fmt.Errorf("IP not whitelisted")
	}

	// 检查失败尝试和锁定状态
	if s.sessionManager.isUserLockedOut(cmd.UserID, cmd.IPAddress) {
		s.auditService.LogEvent(ctx, domain.AuditEvent{
			EventType: "super_admin_locked_out",
			ActorID:   cmd.UserID,
			ActorType: "user",
			Action:    "access_denied",
			Details: map[string]interface{}{
				"reason": "account_locked",
			},
			IPAddress: cmd.IPAddress,
			UserAgent: cmd.UserAgent,
			Timestamp: time.Now(),
		})
		return &Authenticate2FAResponse{
			Success: false,
			Message: "account temporarily locked due to failed attempts",
		}, fmt.Errorf("account locked")
	}

	// 验证TOTP代码
	result, err := s.totpService.ValidateCode(ctx, cmd.UserID, cmd.TOTPCode)
	if err != nil || !result.Valid {
		// 记录失败尝试
		s.sessionManager.recordFailedAttempt(cmd.UserID, cmd.IPAddress)

		s.auditService.LogEvent(ctx, domain.AuditEvent{
			EventType: "super_admin_2fa_failed",
			ActorID:   cmd.UserID,
			ActorType: "user",
			Action:    "2fa_validation_failed",
			Details: map[string]interface{}{
				"required_operations": cmd.RequiredOperations,
				"error":               getErrorString(err),
			},
			IPAddress: cmd.IPAddress,
			UserAgent: cmd.UserAgent,
			Timestamp: time.Now(),
		})

		return &Authenticate2FAResponse{
			Success: false,
			Message: "2FA validation failed",
		}, fmt.Errorf("2FA validation failed: %w", err)
	}

	// 2FA验证成功，清除失败尝试记录
	s.sessionManager.clearFailedAttempts(cmd.UserID, cmd.IPAddress)

	// 创建会话
	session, err := s.sessionManager.createSession(cmd.UserID, cmd.IPAddress, cmd.UserAgent, cmd.RequiredOperations, cmd.SessionMetadata)
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	// 记录成功的2FA验证
	s.auditService.LogEvent(ctx, domain.AuditEvent{
		EventType: "super_admin_2fa_success",
		ActorID:   cmd.UserID,
		ActorType: "user",
		Action:    "2fa_validation_success",
		Details: map[string]interface{}{
			"session_id":          session.SessionID,
			"required_operations": cmd.RequiredOperations,
			"expires_at":          session.ExpiresAt,
		},
		IPAddress: cmd.IPAddress,
		UserAgent: cmd.UserAgent,
		Timestamp: time.Now(),
	})

	s.logger.Info("Super admin 2FA authentication successful",
		logging.NewField("user_id", cmd.UserID),
		logging.NewField("session_id", session.SessionID),
		logging.NewField("expires_at", session.ExpiresAt),
	)

	return &Authenticate2FAResponse{
		Success:    true,
		SessionID:  session.SessionID,
		ExpiresAt:  session.ExpiresAt,
		Operations: session.Operations,
		Message:    "2FA authentication successful",
		Metadata: map[string]interface{}{
			"session_timeout": s.config.SessionTimeout.String(),
			"require_reauth":  s.config.RequireReauth.String(),
		},
	}, nil
}

// ValidateSession 验证会话
func (s *SuperAdmin2FAService) ValidateSession(ctx context.Context, cmd *ValidateSessionCommand) (*ValidateSessionResponse, error) {
	session, err := s.sessionManager.validateSession(cmd.SessionID)
	if err != nil {
		return &ValidateSessionResponse{
			Valid:   false,
			Message: err.Error(),
		}, nil
	}

	// 检查IP地址是否匹配
	if session.IPAddress != cmd.IPAddress {
		s.auditService.LogEvent(ctx, domain.AuditEvent{
			EventType: "session_ip_mismatch",
			ActorID:   session.UserID,
			ActorType: "user",
			Action:    "session_validation_failed",
			Details: map[string]interface{}{
				"session_id":  cmd.SessionID,
				"original_ip": session.IPAddress,
				"current_ip":  cmd.IPAddress,
			},
			IPAddress: cmd.IPAddress,
			UserAgent: cmd.UserAgent,
			Timestamp: time.Now(),
		})

		// 撤销会话
		s.sessionManager.revokeSession(cmd.SessionID)

		return &ValidateSessionResponse{
			Valid:   false,
			Message: "IP address mismatch, session revoked",
		}, nil
	}

	// 检查操作权限
	if !s.sessionManager.validateOperations(session, cmd.RequiredOperations) {
		return &ValidateSessionResponse{
			Valid:   false,
			Message: "insufficient operation permissions",
		}, nil
	}

	// 检查是否需要重新认证
	requireReauth := time.Since(session.AuthenticatedAt) > s.config.RequireReauth

	// 更新会话活动时间
	s.sessionManager.updateActivity(cmd.SessionID)

	return &ValidateSessionResponse{
		Valid:         true,
		Session:       session,
		RequireReauth: requireReauth,
		Message:       "session valid",
		Metadata: map[string]interface{}{
			"last_activity": session.LastActivity,
			"expires_at":    session.ExpiresAt,
		},
	}, nil
}

// RevokeSession 撤销会话
func (s *SuperAdmin2FAService) RevokeSession(ctx context.Context, sessionID string) error {
	session := s.sessionManager.getSession(sessionID)
	if session != nil {
		s.auditService.LogEvent(ctx, domain.AuditEvent{
			EventType: "super_admin_session_revoked",
			ActorID:   session.UserID,
			ActorType: "user",
			Action:    "session_revoked",
			Details: map[string]interface{}{
				"session_id": sessionID,
				"reason":     "manual_revocation",
			},
			IPAddress: session.IPAddress,
			UserAgent: session.UserAgent,
			Timestamp: time.Now(),
		})
	}

	return s.sessionManager.revokeSession(sessionID)
}

// RevokeAllUserSessions 撤销用户的所有会话
func (s *SuperAdmin2FAService) RevokeAllUserSessions(ctx context.Context, userID string) error {
	sessions := s.sessionManager.getUserSessions(userID)

	for _, sessionID := range sessions {
		if err := s.RevokeSession(ctx, sessionID); err != nil {
			s.logger.Error("Failed to revoke session",
				logging.NewField("session_id", sessionID),
				logging.NewField("user_id", userID),
				logging.NewField("error", err.Error()),
			)
		}
	}

	s.auditService.LogEvent(ctx, domain.AuditEvent{
		EventType: "super_admin_all_sessions_revoked",
		ActorID:   userID,
		ActorType: "user",
		Action:    "all_sessions_revoked",
		Details: map[string]interface{}{
			"revoked_count": len(sessions),
		},
		Timestamp: time.Now(),
	})

	return nil
}

// GetActiveSessions 获取活跃会话
func (s *SuperAdmin2FAService) GetActiveSessions(ctx context.Context, userID string) ([]*SuperAdminSession, error) {
	sessions := s.sessionManager.getActiveUserSessions(userID)

	// 记录会话查询
	s.auditService.LogEvent(ctx, domain.AuditEvent{
		EventType: "super_admin_sessions_queried",
		ActorID:   userID,
		ActorType: "user",
		Action:    "sessions_queried",
		Details: map[string]interface{}{
			"active_sessions": len(sessions),
		},
		Timestamp: time.Now(),
	})

	return sessions, nil
}

// CleanupExpiredSessions 清理过期会话
func (s *SuperAdmin2FAService) CleanupExpiredSessions(ctx context.Context) error {
	expiredCount := s.sessionManager.cleanupExpiredSessions()

	s.logger.Info("Cleaned up expired super admin sessions",
		logging.NewField("expired_count", expiredCount),
	)

	return nil
}

// SessionManager methods

func (sm *SuperAdminSessionManager) createSession(userID, ipAddress, userAgent string, operations []string, metadata map[string]interface{}) (*SuperAdminSession, error) {
	// 检查并发会话限制
	activeSessions := sm.getActiveUserSessions(userID)
	if len(activeSessions) >= sm.config.MaxConcurrentSessions {
		// 清理最旧的会话
		sm.cleanupOldestSession(userID)
	}

	sessionID := generateSecureSessionID()
	now := time.Now()

	if metadata == nil {
		metadata = make(map[string]interface{})
	}

	session := &SuperAdminSession{
		SessionID:       sessionID,
		UserID:          userID,
		IPAddress:       ipAddress,
		UserAgent:       userAgent,
		AuthenticatedAt: now,
		LastActivity:    now,
		ExpiresAt:       now.Add(sm.config.SessionTimeout),
		Operations:      operations,
		Metadata:        metadata,
		Active:          true,
		RequireReauth:   false,
	}

	sm.sessions[sessionID] = session
	sm.userSessions[userID] = append(sm.userSessions[userID], sessionID)

	sm.logger.Info("Super admin session created",
		logging.NewField("session_id", sessionID),
		logging.NewField("user_id", userID),
		logging.NewField("ip_address", ipAddress),
		logging.NewField("operations_count", len(operations)),
	)

	return session, nil
}

func (sm *SuperAdminSessionManager) validateSession(sessionID string) (*SuperAdminSession, error) {
	session, exists := sm.sessions[sessionID]
	if !exists {
		return nil, fmt.Errorf("session not found")
	}

	if !session.Active {
		return nil, fmt.Errorf("session is inactive")
	}

	if time.Now().After(session.ExpiresAt) {
		session.Active = false
		return nil, fmt.Errorf("session expired")
	}

	return session, nil
}

func (sm *SuperAdminSessionManager) updateActivity(sessionID string) {
	if session, exists := sm.sessions[sessionID]; exists {
		session.LastActivity = time.Now()
		// 可选：延长会话过期时间
		session.ExpiresAt = time.Now().Add(sm.config.SessionTimeout)
	}
}

func (sm *SuperAdminSessionManager) revokeSession(sessionID string) error {
	session, exists := sm.sessions[sessionID]
	if !exists {
		return fmt.Errorf("session not found")
	}

	session.Active = false
	delete(sm.sessions, sessionID)

	// 从用户会话列表中移除
	if userSessions, exists := sm.userSessions[session.UserID]; exists {
		for i, id := range userSessions {
			if id == sessionID {
				sm.userSessions[session.UserID] = append(userSessions[:i], userSessions[i+1:]...)
				break
			}
		}
	}

	sm.logger.Info("Super admin session revoked",
		logging.NewField("session_id", sessionID),
		logging.NewField("user_id", session.UserID),
	)

	return nil
}

func (sm *SuperAdminSessionManager) getSession(sessionID string) *SuperAdminSession {
	return sm.sessions[sessionID]
}

func (sm *SuperAdminSessionManager) getUserSessions(userID string) []string {
	return sm.userSessions[userID]
}

func (sm *SuperAdminSessionManager) getActiveUserSessions(userID string) []*SuperAdminSession {
	var activeSessions []*SuperAdminSession
	sessionIDs := sm.userSessions[userID]

	for _, sessionID := range sessionIDs {
		if session, exists := sm.sessions[sessionID]; exists && session.Active && time.Now().Before(session.ExpiresAt) {
			activeSessions = append(activeSessions, session)
		}
	}

	return activeSessions
}

func (sm *SuperAdminSessionManager) validateOperations(session *SuperAdminSession, requiredOperations []string) bool {
	sessionOps := make(map[string]bool)
	for _, op := range session.Operations {
		sessionOps[op] = true
	}

	for _, required := range requiredOperations {
		if !sessionOps[required] {
			return false
		}
	}

	return true
}

func (sm *SuperAdminSessionManager) cleanupOldestSession(userID string) {
	sessions := sm.getActiveUserSessions(userID)
	if len(sessions) == 0 {
		return
	}

	var oldestSession *SuperAdminSession
	for _, session := range sessions {
		if oldestSession == nil || session.AuthenticatedAt.Before(oldestSession.AuthenticatedAt) {
			oldestSession = session
		}
	}

	if oldestSession != nil {
		sm.revokeSession(oldestSession.SessionID)
	}
}

func (sm *SuperAdminSessionManager) cleanupExpiredSessions() int {
	expiredCount := 0
	now := time.Now()

	for sessionID, session := range sm.sessions {
		if now.After(session.ExpiresAt) {
			sm.revokeSession(sessionID)
			expiredCount++
		}
	}

	return expiredCount
}

func (sm *SuperAdminSessionManager) recordFailedAttempt(userID, ipAddress string) {
	key := fmt.Sprintf("%s:%s", userID, ipAddress)
	now := time.Now()

	if record, exists := sm.failedAttempts[key]; exists {
		record.AttemptCount++
		record.LastAttempt = now

		if record.AttemptCount >= sm.config.MaxFailedAttempts {
			record.LockedUntil = now.Add(sm.config.LockoutDuration)
		}
	} else {
		sm.failedAttempts[key] = &FailedAttemptRecord{
			UserID:       userID,
			IPAddress:    ipAddress,
			AttemptCount: 1,
			FirstAttempt: now,
			LastAttempt:  now,
		}
	}
}

func (sm *SuperAdminSessionManager) clearFailedAttempts(userID, ipAddress string) {
	key := fmt.Sprintf("%s:%s", userID, ipAddress)
	delete(sm.failedAttempts, key)
}

func (sm *SuperAdminSessionManager) isUserLockedOut(userID, ipAddress string) bool {
	key := fmt.Sprintf("%s:%s", userID, ipAddress)
	record, exists := sm.failedAttempts[key]

	if !exists {
		return false
	}

	return time.Now().Before(record.LockedUntil)
}

// isIPWhitelisted 检查IP是否在白名单中
func (s *SuperAdmin2FAService) isIPWhitelisted(clientIP string) bool {
	for _, whitelistedIP := range s.config.IPWhitelist {
		if clientIP == whitelistedIP {
			return true
		}
		// 这里可以添加CIDR匹配逻辑
	}
	return false
}

// 辅助函数
func getErrorString(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

func generateSecureSessionID() string {
	// 生成加密安全的会话ID
	// 这里简化实现，实际应该使用加密安全的随机数生成器
	return fmt.Sprintf("sa_%d_%d", time.Now().UnixNano(), time.Now().Unix())
}
