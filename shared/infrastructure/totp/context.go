package totp

import (
	"context"
	"net/http"
	"strings"
)

// Context keys for client information
type contextKey string

const (
	ClientIPKey    contextKey = "client_ip"
	UserAgentKey   contextKey = "user_agent"
	RequestKey     contextKey = "http_request"
)

// ClientInfo 客户端信息
type ClientInfo struct {
	IP        string `json:"ip"`
	UserAgent string `json:"user_agent"`
}

// WithClientInfo 将客户端信息添加到上下文
func WithClientInfo(ctx context.Context, clientIP, userAgent string) context.Context {
	ctx = context.WithValue(ctx, ClientIPKey, clientIP)
	ctx = context.WithValue(ctx, UserAgentKey, userAgent)
	return ctx
}

// WithHTTPRequest 将HTTP请求添加到上下文
func WithHTTPRequest(ctx context.Context, r *http.Request) context.Context {
	ctx = context.WithValue(ctx, RequestKey, r)
	
	// 提取客户端IP
	clientIP := extractClientIP(r)
	ctx = context.WithValue(ctx, ClientIPKey, clientIP)
	
	// 提取User-Agent
	userAgent := r.UserAgent()
	ctx = context.WithValue(ctx, UserAgentKey, userAgent)
	
	return ctx
}

// GetClientInfo 从上下文获取客户端信息
func GetClientInfo(ctx context.Context) *ClientInfo {
	clientIP := getClientIP(ctx)
	userAgent := getUserAgent(ctx)
	
	return &ClientInfo{
		IP:        clientIP,
		UserAgent: userAgent,
	}
}

// getClientIP 从上下文获取客户端IP
func getClientIP(ctx context.Context) string {
	if ip, ok := ctx.Value(ClientIPKey).(string); ok && ip != "" {
		return ip
	}
	
	// 尝试从HTTP请求中提取
	if req, ok := ctx.Value(RequestKey).(*http.Request); ok {
		return extractClientIP(req)
	}
	
	return ""
}

// getUserAgent 从上下文获取User-Agent
func getUserAgent(ctx context.Context) string {
	if ua, ok := ctx.Value(UserAgentKey).(string); ok && ua != "" {
		return ua
	}
	
	// 尝试从HTTP请求中提取
	if req, ok := ctx.Value(RequestKey).(*http.Request); ok {
		return req.UserAgent()
	}
	
	return ""
}

// extractClientIP 从HTTP请求中提取真实客户端IP
func extractClientIP(r *http.Request) string {
	// 优先级顺序：X-Real-IP > X-Forwarded-For > RemoteAddr
	
	// 检查 X-Real-IP 头
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		return strings.TrimSpace(realIP)
	}
	
	// 检查 X-Forwarded-For 头（可能包含多个IP，取第一个）
	if forwardedFor := r.Header.Get("X-Forwarded-For"); forwardedFor != "" {
		ips := strings.Split(forwardedFor, ",")
		if len(ips) > 0 {
			return strings.TrimSpace(ips[0])
		}
	}
	
	// 检查 CF-Connecting-IP 头（Cloudflare）
	if cfIP := r.Header.Get("CF-Connecting-IP"); cfIP != "" {
		return strings.TrimSpace(cfIP)
	}
	
	// 检查 X-Forwarded 头
	if forwarded := r.Header.Get("X-Forwarded"); forwarded != "" {
		// X-Forwarded: for=192.168.1.1;proto=http;by=203.0.113.43
		parts := strings.Split(forwarded, ";")
		for _, part := range parts {
			if strings.HasPrefix(strings.TrimSpace(part), "for=") {
				ip := strings.TrimPrefix(strings.TrimSpace(part), "for=")
				return strings.TrimSpace(ip)
			}
		}
	}
	
	// 最后使用 RemoteAddr
	if r.RemoteAddr != "" {
		// RemoteAddr 格式通常是 "IP:Port"，需要分离IP部分
		if idx := strings.LastIndex(r.RemoteAddr, ":"); idx != -1 {
			return r.RemoteAddr[:idx]
		}
		return r.RemoteAddr
	}
	
	return ""
}

// IsValidIP 检查IP地址是否有效
func IsValidIP(ip string) bool {
	if ip == "" {
		return false
	}
	
	// 排除本地地址和保留地址
	if ip == "127.0.0.1" || ip == "::1" || ip == "localhost" {
		return false
	}
	
	// 排除私有网络地址（在生产环境中可能需要调整）
	if strings.HasPrefix(ip, "192.168.") || 
	   strings.HasPrefix(ip, "10.") || 
	   strings.HasPrefix(ip, "172.16.") ||
	   strings.HasPrefix(ip, "172.17.") ||
	   strings.HasPrefix(ip, "172.18.") ||
	   strings.HasPrefix(ip, "172.19.") ||
	   strings.HasPrefix(ip, "172.20.") ||
	   strings.HasPrefix(ip, "172.21.") ||
	   strings.HasPrefix(ip, "172.22.") ||
	   strings.HasPrefix(ip, "172.23.") ||
	   strings.HasPrefix(ip, "172.24.") ||
	   strings.HasPrefix(ip, "172.25.") ||
	   strings.HasPrefix(ip, "172.26.") ||
	   strings.HasPrefix(ip, "172.27.") ||
	   strings.HasPrefix(ip, "172.28.") ||
	   strings.HasPrefix(ip, "172.29.") ||
	   strings.HasPrefix(ip, "172.30.") ||
	   strings.HasPrefix(ip, "172.31.") {
		return false
	}
	
	return true
}

// SanitizeUserAgent 清理User-Agent字符串
func SanitizeUserAgent(userAgent string) string {
	if len(userAgent) > 500 {
		return userAgent[:500] + "..."
	}
	return userAgent
}

// GetClientInfoFromContext 从上下文获取客户端信息（向后兼容）
func GetClientInfoFromContext(ctx context.Context) (string, string) {
	info := GetClientInfo(ctx)
	return info.IP, info.UserAgent
}