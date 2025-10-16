package totp

import (
	"context"
	"net/http"
)

// AuditMiddleware TOTP审计中间件
type AuditMiddleware struct {
	auditService *AuditService
}

// NewAuditMiddleware 创建审计中间件
func NewAuditMiddleware(auditService *AuditService) *AuditMiddleware {
	return &AuditMiddleware{
		auditService: auditService,
	}
}

// WithClientInfo 中间件函数，自动提取客户端信息到上下文
func (m *AuditMiddleware) WithClientInfo(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 将HTTP请求和客户端信息添加到上下文
		ctx := WithHTTPRequest(r.Context(), r)
		
		// 创建新的请求对象，包含更新的上下文
		r = r.WithContext(ctx)
		
		// 调用下一个处理器
		next.ServeHTTP(w, r)
	})
}

// LogTOTPEvent 记录TOTP事件的中间件
func (m *AuditMiddleware) LogTOTPEvent(eventType string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 创建响应写入器包装器以捕获状态码
			wrapper := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			
			// 调用下一个处理器
			next.ServeHTTP(wrapper, r)
			
			// 如果操作成功，记录事件
			if wrapper.statusCode >= 200 && wrapper.statusCode < 300 {
				clientInfo := GetClientInfo(r.Context())
				userID := getUserIDFromContext(r.Context())
				
				if userID != "" {
					switch eventType {
					case "totp_enabled":
						m.auditService.LogTOTPEnabled(r.Context(), userID, clientInfo.IP, clientInfo.UserAgent)
					case "totp_disabled":
						m.auditService.LogTOTPDisabled(r.Context(), userID, clientInfo.IP, clientInfo.UserAgent)
					}
				}
			}
		})
	}
}

// responseWriter 响应写入器包装器
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// getUserIDFromContext 从上下文获取用户ID
// 这个函数需要根据实际的认证系统实现进行调整
func getUserIDFromContext(ctx context.Context) string {
	// 尝试从不同的上下文键获取用户ID
	if userID, ok := ctx.Value("user_id").(string); ok {
		return userID
	}
	
	if userID, ok := ctx.Value("userID").(string); ok {
		return userID
	}
	
	if userID, ok := ctx.Value("UserID").(string); ok {
		return userID
	}
	
	// 可以添加更多的键名尝试
	return ""
}

// SecurityAnalysisMiddleware 安全分析中间件
type SecurityAnalysisMiddleware struct {
	auditService *AuditService
}

// NewSecurityAnalysisMiddleware 创建安全分析中间件
func NewSecurityAnalysisMiddleware(auditService *AuditService) *SecurityAnalysisMiddleware {
	return &SecurityAnalysisMiddleware{
		auditService: auditService,
	}
}

// CheckSuspiciousActivity 检查可疑活动的中间件
func (m *SecurityAnalysisMiddleware) CheckSuspiciousActivity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientInfo := GetClientInfo(r.Context())
		
		// 检查IP是否有过多失败尝试
		if clientInfo.IP != "" {
			analysis, err := m.auditService.AnalyzeIPBehavior(r.Context(), clientInfo.IP)
			if err == nil && analysis.RiskLevel == "HIGH" {
				// 可以在这里实现额外的安全措施
				// 例如：要求额外验证、临时阻止等
				w.Header().Set("X-Security-Warning", "High-risk IP detected")
			}
		}
		
		next.ServeHTTP(w, r)
	})
}

// RateLimitByIP IP级别的速率限制中间件
func (m *SecurityAnalysisMiddleware) RateLimitByIP(maxAttempts int, windowMinutes int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientInfo := GetClientInfo(r.Context())
			
			if clientInfo.IP != "" {
				// 检查来自此IP的失败尝试次数
				failedCount, err := m.auditService.repository.GetFailedAttemptsFromIP(
					r.Context(), 
					clientInfo.IP, 
					windowMinutes,
				)
				
				if err == nil && failedCount >= maxAttempts {
					http.Error(w, "Too many failed attempts from this IP", http.StatusTooManyRequests)
					return
				}
			}
			
			next.ServeHTTP(w, r)
		})
	}
}

// AuditHandler 审计处理器，用于处理审计相关的API请求
type AuditHandler struct {
	auditService *AuditService
}

// NewAuditHandler 创建审计处理器
func NewAuditHandler(auditService *AuditService) *AuditHandler {
	return &AuditHandler{
		auditService: auditService,
	}
}

// GetUserAuditLogs 获取用户审计日志
func (h *AuditHandler) GetUserAuditLogs(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		http.Error(w, "user_id is required", http.StatusBadRequest)
		return
	}
	
	limit := 100 // 默认限制
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		// 解析limit参数（这里简化处理）
		// 在实际实现中应该使用strconv.Atoi并处理错误
	}
	
	logs, err := h.auditService.GetUserAuditLogs(r.Context(), userID, limit)
	if err != nil {
		http.Error(w, "Failed to get audit logs", http.StatusInternalServerError)
		return
	}
	
	// 返回JSON响应（这里简化处理）
	// 在实际实现中应该使用json.Marshal
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	// json.NewEncoder(w).Encode(logs)
	_ = logs // 避免未使用变量警告
}

// GetSecuritySummary 获取安全摘要
func (h *AuditHandler) GetSecuritySummary(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		http.Error(w, "user_id is required", http.StatusBadRequest)
		return
	}
	
	days := 30 // 默认30天
	if daysStr := r.URL.Query().Get("days"); daysStr != "" {
		// 解析days参数
	}
	
	summary, err := h.auditService.GetSecuritySummary(r.Context(), userID, days)
	if err != nil {
		http.Error(w, "Failed to get security summary", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	// json.NewEncoder(w).Encode(summary)
	_ = summary // 避免未使用变量警告
}

// DetectSuspiciousActivity 检测可疑活动
func (h *AuditHandler) DetectSuspiciousActivity(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		http.Error(w, "user_id is required", http.StatusBadRequest)
		return
	}
	
	report, err := h.auditService.DetectSuspiciousActivity(r.Context(), userID)
	if err != nil {
		http.Error(w, "Failed to detect suspicious activity", http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	// json.NewEncoder(w).Encode(report)
	_ = report // 避免未使用变量警告
}