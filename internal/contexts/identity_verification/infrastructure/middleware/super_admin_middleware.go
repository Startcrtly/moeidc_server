package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"moeserver/internal/contexts/identity_verification/domain"
	"moeserver/shared/infrastructure/logging"
	"moeserver/shared/infrastructure/totp"
)

// SuperAdminMiddleware 超级管理员2FA验证中间件
type SuperAdminMiddleware struct {
	totpService    totp.TOTPService
	rbacService    domain.RBACService
	auditService   domain.AuditService
	sessionManager *SuperAdminSessionManager
	logger         logging.Logger
	config         *SuperAdminConfig
}

// SuperAdminConfig 超级管理员配置
type SuperAdminConfig struct {
	SessionTimeout        time.Duration `json:"session_timeout"`         // 会话超时时间
	RequireReauth         time.Duration `json:"require_reauth"`          // 重新认证间隔
	MaxConcurrentSessions int           `json:"max_concurrent_sessions"` // 最大并发会话数
	AllowedOperations     []string      `json:"allowed_operations"`      // 允许的操作列表
	IPWhitelist           []string      `json:"ip_whitelist"`            // IP白名单
	RequireSecureHeaders  bool          `json:"require_secure_headers"`  // 是否要求安全头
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
	Operations      []string               `json:"operations"` // 已授权的操作
	Metadata        map[string]interface{} `json:"metadata"`   // 额外元数据
	Active          bool                   `json:"active"`
}

// SuperAdminSessionManager 超级管理员会话管理器
type SuperAdminSessionManager struct {
	sessions map[string]*SuperAdminSession
	config   *SuperAdminConfig
	logger   logging.Logger
}

// NewSuperAdminSessionManager 创建超级管理员会话管理器
func NewSuperAdminSessionManager(config *SuperAdminConfig, logger logging.Logger) *SuperAdminSessionManager {
	return &SuperAdminSessionManager{
		sessions: make(map[string]*SuperAdminSession),
		config:   config,
		logger:   logger,
	}
}

// CreateSession 创建新会话
func (sm *SuperAdminSessionManager) CreateSession(userID, ipAddress, userAgent string, operations []string) (*SuperAdminSession, error) {
	// 检查并发会话限制
	activeSessions := sm.getActiveSessionsForUser(userID)
	if len(activeSessions) >= sm.config.MaxConcurrentSessions {
		// 清理最旧的会话
		sm.cleanupOldestSession(userID)
	}

	sessionID := generateSessionID()
	now := time.Now()

	session := &SuperAdminSession{
		SessionID:       sessionID,
		UserID:          userID,
		IPAddress:       ipAddress,
		UserAgent:       userAgent,
		AuthenticatedAt: now,
		LastActivity:    now,
		ExpiresAt:       now.Add(sm.config.SessionTimeout),
		Operations:      operations,
		Metadata:        make(map[string]interface{}),
		Active:          true,
	}

	sm.sessions[sessionID] = session

	sm.logger.Info("Super admin session created",
		logging.NewField("session_id", sessionID),
		logging.NewField("user_id", userID),
		logging.NewField("ip_address", ipAddress),
		logging.NewField("operations_count", len(operations)),
	)

	return session, nil
}

// ValidateSession 验证会话
func (sm *SuperAdminSessionManager) ValidateSession(sessionID string) (*SuperAdminSession, error) {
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

	// 更新最后活动时间
	session.LastActivity = time.Now()

	return session, nil
}

// ExtendSession 延长会话
func (sm *SuperAdminSessionManager) ExtendSession(sessionID string) error {
	session, exists := sm.sessions[sessionID]
	if !exists {
		return fmt.Errorf("session not found")
	}

	session.ExpiresAt = time.Now().Add(sm.config.SessionTimeout)
	session.LastActivity = time.Now()

	return nil
}

// RevokeSession 撤销会话
func (sm *SuperAdminSessionManager) RevokeSession(sessionID string) error {
	session, exists := sm.sessions[sessionID]
	if !exists {
		return fmt.Errorf("session not found")
	}

	session.Active = false
	delete(sm.sessions, sessionID)

	sm.logger.Info("Super admin session revoked",
		logging.NewField("session_id", sessionID),
		logging.NewField("user_id", session.UserID),
	)

	return nil
}

// getActiveSessionsForUser 获取用户的活跃会话
func (sm *SuperAdminSessionManager) getActiveSessionsForUser(userID string) []*SuperAdminSession {
	var sessions []*SuperAdminSession
	for _, session := range sm.sessions {
		if session.UserID == userID && session.Active && time.Now().Before(session.ExpiresAt) {
			sessions = append(sessions, session)
		}
	}
	return sessions
}

// cleanupOldestSession 清理最旧的会话
func (sm *SuperAdminSessionManager) cleanupOldestSession(userID string) {
	var oldestSession *SuperAdminSession
	var oldestSessionID string

	for sessionID, session := range sm.sessions {
		if session.UserID == userID && session.Active {
			if oldestSession == nil || session.AuthenticatedAt.Before(oldestSession.AuthenticatedAt) {
				oldestSession = session
				oldestSessionID = sessionID
			}
		}
	}

	if oldestSession != nil {
		sm.RevokeSession(oldestSessionID)
	}
}

// NewSuperAdminMiddleware 创建超级管理员中间件
func NewSuperAdminMiddleware(
	totpService totp.TOTPService,
	rbacService domain.RBACService,
	auditService domain.AuditService,
	config *SuperAdminConfig,
	logger logging.Logger,
) *SuperAdminMiddleware {
	sessionManager := NewSuperAdminSessionManager(config, logger)

	return &SuperAdminMiddleware{
		totpService:    totpService,
		rbacService:    rbacService,
		auditService:   auditService,
		sessionManager: sessionManager,
		logger:         logger,
		config:         config,
	}
}

// RequireSuperAdmin2FA 要求超级管理员2FA验证的中间件
func (m *SuperAdminMiddleware) RequireSuperAdmin2FA(requiredOperations []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			// 获取用户ID（从JWT或其他认证机制）
			userID := getUserIDFromRequest(r)
			if userID == "" {
				m.handleAuthError(w, r, "user not authenticated", http.StatusUnauthorized)
				return
			}

			// 检查是否为超级管理员
			isSuperAdmin, err := m.rbacService.IsSuperAdmin(ctx, userID)
			if err != nil {
				m.logger.Error("Failed to check super admin status",
					logging.NewField("user_id", userID),
					logging.NewField("error", err.Error()),
				)
				m.handleAuthError(w, r, "authorization check failed", http.StatusInternalServerError)
				return
			}

			if !isSuperAdmin {
				m.auditService.LogSensitiveOperation(ctx, domain.SensitiveOperationAuditEvent{
					OperationType:  "unauthorized_super_admin_access",
					OperatorID:     userID,
					OperatorType:   "user",
					TargetResource: "super_admin_access",
					IPAddress:      getClientIP(r),
					UserAgent:      r.UserAgent(),
					OperatedAt:     time.Now(),
					Success:        false,
					ErrorMessage:   "not_super_admin",
					Details: map[string]interface{}{
						"required_operations": requiredOperations,
						"reason":              "not_super_admin",
					},
				})
				m.handleAuthError(w, r, "super admin access required", http.StatusForbidden)
				return
			}

			// 检查IP白名单
			if len(m.config.IPWhitelist) > 0 {
				clientIP := getClientIP(r)
				if !m.isIPWhitelisted(clientIP) {
					m.auditService.LogSensitiveOperation(ctx, domain.SensitiveOperationAuditEvent{
						OperationType:  "ip_not_whitelisted",
						OperatorID:     userID,
						OperatorType:   "user",
						TargetResource: "super_admin_access",
						IPAddress:      clientIP,
						UserAgent:      r.UserAgent(),
						OperatedAt:     time.Now(),
						Success:        false,
						ErrorMessage:   "IP not whitelisted",
						Details: map[string]interface{}{
							"client_ip": clientIP,
							"whitelist": m.config.IPWhitelist,
						},
					})
					m.handleAuthError(w, r, "IP not whitelisted", http.StatusForbidden)
					return
				}
			}

			// 检查安全头
			if m.config.RequireSecureHeaders {
				if !m.validateSecureHeaders(r) {
					m.handleAuthError(w, r, "required security headers missing", http.StatusBadRequest)
					return
				}
			}

			// 检查现有会话
			sessionID := getSessionIDFromRequest(r)
			if sessionID != "" {
				session, err := m.sessionManager.ValidateSession(sessionID)
				if err == nil && m.validateSessionOperations(session, requiredOperations) {
					// 会话有效且有权限，延长会话并继续
					m.sessionManager.ExtendSession(sessionID)
					ctx = context.WithValue(ctx, "super_admin_session", session)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}

			// 需要2FA验证
			m.handle2FAChallenge(w, r, userID, requiredOperations)
		})
	}
}

// handle2FAChallenge 处理2FA挑战
func (m *SuperAdminMiddleware) handle2FAChallenge(w http.ResponseWriter, r *http.Request, userID string, requiredOperations []string) {
	// 检查是否提供了2FA代码
	totpCode := r.Header.Get("X-TOTP-Code")
	if totpCode == "" {
		// 返回2FA挑战
		m.send2FAChallenge(w, r, userID, requiredOperations)
		return
	}

	// 验证2FA代码
	ctx := r.Context()
	result, err := m.totpService.ValidateCode(ctx, userID, totpCode)
	if err != nil || !result.Valid {
		m.logger.Error("2FA validation failed for super admin",
			logging.NewField("user_id", userID),
			logging.NewField("error", err),
		)

		m.auditService.LogSensitiveOperation(ctx, domain.SensitiveOperationAuditEvent{
			OperationType:  "super_admin_2fa_failed",
			OperatorID:     userID,
			OperatorType:   "user",
			TargetResource: "super_admin_access",
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			OperatedAt:     time.Now(),
			Success:        false,
			ErrorMessage:   getErrorString(err),
			Details: map[string]interface{}{
				"required_operations": requiredOperations,
				"action":              "2fa_validation_failed",
			},
		})

		m.handleAuthError(w, r, "2FA validation failed", http.StatusUnauthorized)
		return
	}

	// 2FA验证成功，创建会话
	session, err := m.sessionManager.CreateSession(
		userID,
		getClientIP(r),
		r.UserAgent(),
		requiredOperations,
	)
	if err != nil {
		m.logger.Error("Failed to create super admin session",
			logging.NewField("user_id", userID),
			logging.NewField("error", err.Error()),
		)
		m.handleAuthError(w, r, "session creation failed", http.StatusInternalServerError)
		return
	}

	// 记录成功的2FA验证
	m.auditService.LogSensitiveOperation(ctx, domain.SensitiveOperationAuditEvent{
		OperationType:  "super_admin_2fa_success",
		OperatorID:     userID,
		OperatorType:   "user",
		TargetResource: "super_admin_access",
		IPAddress:      getClientIP(r),
		UserAgent:      r.UserAgent(),
		OperatedAt:     time.Now(),
		Success:        true,
		ErrorMessage:   "",
		Details: map[string]interface{}{
			"session_id":          session.SessionID,
			"required_operations": requiredOperations,
			"action":              "2fa_validation_success",
		},
	})

	// 设置会话cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "super_admin_session",
		Value:    session.SessionID,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		Expires:  session.ExpiresAt,
	})

	// 将会话添加到上下文并继续处理请求
	ctx = context.WithValue(ctx, "super_admin_session", session)

	// 这里需要重新处理原始请求，因为这是2FA验证的响应
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":    true,
		"session_id": session.SessionID,
		"expires_at": session.ExpiresAt,
		"message":    "2FA verification successful",
	})
}

// send2FAChallenge 发送2FA挑战
func (m *SuperAdminMiddleware) send2FAChallenge(w http.ResponseWriter, r *http.Request, userID string, requiredOperations []string) {
	// 检查用户是否启用了TOTP
	ctx := r.Context()
	status, err := m.totpService.GetTOTPStatus(ctx, userID)
	if err != nil || !status.Enabled {
		m.handleAuthError(w, r, "2FA not enabled for super admin", http.StatusForbidden)
		return
	}

	// 记录2FA挑战
	m.auditService.LogSensitiveOperation(ctx, domain.SensitiveOperationAuditEvent{
		OperationType:  "super_admin_2fa_challenge",
		OperatorID:     userID,
		OperatorType:   "user",
		TargetResource: "super_admin_access",
		IPAddress:      getClientIP(r),
		UserAgent:      r.UserAgent(),
		OperatedAt:     time.Now(),
		Success:        true,
		ErrorMessage:   "",
		Details: map[string]interface{}{
			"required_operations": requiredOperations,
			"action":              "2fa_challenge_sent",
		},
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error":               "2FA required",
		"challenge_type":      "totp",
		"required_operations": requiredOperations,
		"message":             "Please provide TOTP code in X-TOTP-Code header",
	})
}

// handleAuthError 处理认证错误
func (m *SuperAdminMiddleware) handleAuthError(w http.ResponseWriter, r *http.Request, message string, statusCode int) {
	m.logger.Error("Super admin authentication error",
		logging.NewField("message", message),
		logging.NewField("status_code", statusCode),
		logging.NewField("ip_address", getClientIP(r)),
		logging.NewField("user_agent", r.UserAgent()),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error":     message,
		"code":      statusCode,
		"timestamp": time.Now(),
	})
}

// validateSessionOperations 验证会话操作权限
func (m *SuperAdminMiddleware) validateSessionOperations(session *SuperAdminSession, requiredOperations []string) bool {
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

// isIPWhitelisted 检查IP是否在白名单中
func (m *SuperAdminMiddleware) isIPWhitelisted(clientIP string) bool {
	for _, whitelistedIP := range m.config.IPWhitelist {
		if clientIP == whitelistedIP {
			return true
		}
		// 这里可以添加CIDR匹配逻辑
	}
	return false
}

// validateSecureHeaders 验证安全头
func (m *SuperAdminMiddleware) validateSecureHeaders(r *http.Request) bool {
	// 检查必需的安全头
	requiredHeaders := []string{
		"X-Requested-With",
		"X-CSRF-Token",
	}

	for _, header := range requiredHeaders {
		if r.Header.Get(header) == "" {
			return false
		}
	}

	return true
}

// 辅助函数
func getUserIDFromRequest(r *http.Request) string {
	// 从JWT token或其他认证机制获取用户ID
	if userID := r.Header.Get("X-User-ID"); userID != "" {
		return userID
	}

	// 从上下文获取
	if userID, ok := r.Context().Value("user_id").(string); ok {
		return userID
	}

	return ""
}

func getSessionIDFromRequest(r *http.Request) string {
	// 从cookie获取会话ID
	if cookie, err := r.Cookie("super_admin_session"); err == nil {
		return cookie.Value
	}

	// 从header获取
	return r.Header.Get("X-Session-ID")
}

func getClientIP(r *http.Request) string {
	// 检查X-Forwarded-For头
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0])
	}

	// 检查X-Real-IP头
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// 使用RemoteAddr
	ip := r.RemoteAddr
	if idx := strings.LastIndex(ip, ":"); idx != -1 {
		ip = ip[:idx]
	}

	return ip
}

func getErrorString(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

func generateSessionID() string {
	// 生成安全的会话ID
	// 这里简化实现，实际应该使用加密安全的随机数生成器
	return fmt.Sprintf("sa_%d_%d", time.Now().UnixNano(), time.Now().Unix())
}
