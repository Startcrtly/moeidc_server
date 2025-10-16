// Package application 包含认证上下文应用层
package application

import (
	"net"
	"strings"

	"github.com/gin-gonic/gin"
)

// TrustedProxyConfig 可信代理配置
type TrustedProxyConfig struct {
	// TrustedProxies 可信代理IP列表或CIDR块
	TrustedProxies []string
	// TrustAll 是否信任所有代理（仅用于开发环境）
	TrustAll bool
}

// DefaultTrustedProxyConfig 默认可信代理配置
var DefaultTrustedProxyConfig = &TrustedProxyConfig{
	TrustedProxies: []string{
		"127.0.0.1/8",    // 本地回环
		"10.0.0.0/8",     // 私有网络A类
		"172.16.0.0/12",  // 私有网络B类
		"192.168.0.0/16", // 私有网络C类
		"::1/128",        // IPv6本地回环
		"fc00::/7",       // IPv6唯一本地地址
	},
	TrustAll: false,
}

// ExtractClientIP 从HTTP请求中提取客户端真实IP地址
// 按优先级处理：X-Forwarded-For -> X-Real-IP -> RemoteAddr
// 支持可信代理检测和IPv4/IPv6处理
func ExtractClientIP(c *gin.Context) string {
	return ExtractClientIPWithConfig(c, DefaultTrustedProxyConfig)
}

// ExtractClientIPWithConfig 使用指定配置提取客户端IP
func ExtractClientIPWithConfig(c *gin.Context, config *TrustedProxyConfig) string {
	if config == nil {
		config = DefaultTrustedProxyConfig
	}

	// 获取直接连接的客户端IP
	remoteAddr := c.Request.RemoteAddr
	directIP := extractIPFromAddr(remoteAddr)

	// 如果不信任代理或直接IP不是可信代理，直接返回
	if !config.TrustAll && !isTrustedProxy(directIP, config) {
		return directIP
	}

	// 尝试从X-Forwarded-For头获取真实客户端IP
	if forwardedFor := c.GetHeader("X-Forwarded-For"); forwardedFor != "" {
		if clientIP := extractFromXForwardedFor(forwardedFor, config); clientIP != "" {
			return clientIP
		}
	}

	// 尝试从X-Real-IP头获取
	if realIP := c.GetHeader("X-Real-IP"); realIP != "" {
		if cleanIP := cleanAndValidateIP(realIP); cleanIP != "" {
			return cleanIP
		}
	}

	// 尝试从其他常见的代理头获取
	proxyHeaders := []string{
		"X-Forwarded",
		"X-Cluster-Client-IP",
		"Forwarded-For",
		"Forwarded",
	}

	for _, header := range proxyHeaders {
		if headerValue := c.GetHeader(header); headerValue != "" {
			if clientIP := extractFromProxyHeader(headerValue); clientIP != "" {
				return clientIP
			}
		}
	}

	// 如果都没有找到，返回直接连接的IP
	return directIP
}

// ExtractUserAgent 从HTTP请求中提取User-Agent信息
func ExtractUserAgent(c *gin.Context) string {
	userAgent := c.GetHeader("User-Agent")
	if userAgent == "" {
		return "Unknown"
	}

	// 清理和验证User-Agent字符串
	userAgent = strings.TrimSpace(userAgent)

	// 限制长度以防止过长的User-Agent
	const maxUserAgentLength = 512
	if len(userAgent) > maxUserAgentLength {
		userAgent = userAgent[:maxUserAgentLength]
	}

	return userAgent
}

// ExtractClientInfo 提取完整的客户端信息
func ExtractClientInfo(c *gin.Context) ClientInfo {
	return ExtractClientInfoWithConfig(c, DefaultTrustedProxyConfig)
}

// ExtractClientInfoWithConfig 使用指定配置提取完整的客户端信息
func ExtractClientInfoWithConfig(c *gin.Context, config *TrustedProxyConfig) ClientInfo {
	return ClientInfo{
		IPAddress: ExtractClientIPWithConfig(c, config),
		UserAgent: ExtractUserAgent(c),
		DeviceID:  extractDeviceID(c),
	}
}

// extractIPFromAddr 从地址字符串中提取IP部分
func extractIPFromAddr(addr string) string {
	if addr == "" {
		return ""
	}

	// 处理IPv6地址格式 [::1]:port
	if strings.HasPrefix(addr, "[") {
		if idx := strings.LastIndex(addr, "]"); idx != -1 {
			return addr[1:idx]
		}
	}

	// 处理IPv4地址格式 127.0.0.1:port
	if idx := strings.LastIndex(addr, ":"); idx != -1 {
		ip := addr[:idx]
		if net.ParseIP(ip) != nil {
			return ip
		}
	}

	// 如果没有端口，直接验证是否为有效IP
	if net.ParseIP(addr) != nil {
		return addr
	}

	return ""
}

// extractFromXForwardedFor 从X-Forwarded-For头中提取客户端IP
func extractFromXForwardedFor(forwardedFor string, config *TrustedProxyConfig) string {
	// X-Forwarded-For格式: client, proxy1, proxy2
	ips := strings.Split(forwardedFor, ",")

	// 从左到右查找第一个非可信代理的IP
	for _, ip := range ips {
		cleanIP := cleanAndValidateIP(ip)
		if cleanIP == "" {
			continue
		}

		// 如果配置为信任所有代理，返回第一个有效IP
		if config.TrustAll {
			return cleanIP
		}

		// 如果不是可信代理IP，则认为是真实客户端IP
		if !isTrustedProxy(cleanIP, config) {
			return cleanIP
		}
	}

	// 如果所有IP都是可信代理，返回第一个有效IP
	if len(ips) > 0 {
		return cleanAndValidateIP(ips[0])
	}

	return ""
}

// extractFromProxyHeader 从其他代理头中提取IP
func extractFromProxyHeader(headerValue string) string {
	// 处理Forwarded头的RFC 7239格式
	if strings.Contains(headerValue, "for=") {
		parts := strings.Split(headerValue, ";")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, "for=") {
				forValue := strings.TrimPrefix(part, "for=")
				forValue = strings.Trim(forValue, `"`)

				// 处理IPv6格式 [::1]:port 或 IPv4格式
				if strings.HasPrefix(forValue, "[") {
					if idx := strings.Index(forValue, "]"); idx != -1 {
						return forValue[1:idx]
					}
				} else {
					if idx := strings.Index(forValue, ":"); idx != -1 {
						return forValue[:idx]
					}
					return forValue
				}
			}
		}
	}

	// 对于其他格式，尝试提取第一个IP
	ips := strings.FieldsFunc(headerValue, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	})

	for _, ip := range ips {
		if cleanIP := cleanAndValidateIP(ip); cleanIP != "" {
			return cleanIP
		}
	}

	return ""
}

// cleanAndValidateIP 清理和验证IP地址
func cleanAndValidateIP(ip string) string {
	if ip == "" {
		return ""
	}

	// 移除空白字符和引号
	ip = strings.TrimSpace(ip)
	ip = strings.Trim(ip, `"'`)

	// 验证是否为有效IP地址
	if parsedIP := net.ParseIP(ip); parsedIP != nil {
		return parsedIP.String()
	}

	return ""
}

// isTrustedProxy 检查IP是否为可信代理
func isTrustedProxy(ip string, config *TrustedProxyConfig) bool {
	if config.TrustAll {
		return true
	}

	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}

	for _, trustedRange := range config.TrustedProxies {
		if strings.Contains(trustedRange, "/") {
			// CIDR格式
			_, cidr, err := net.ParseCIDR(trustedRange)
			if err != nil {
				continue
			}
			if cidr.Contains(parsedIP) {
				return true
			}
		} else {
			// 单个IP地址
			if trustedIP := net.ParseIP(trustedRange); trustedIP != nil {
				if trustedIP.Equal(parsedIP) {
					return true
				}
			}
		}
	}

	return false
}

// extractDeviceID 从请求中提取设备ID
func extractDeviceID(c *gin.Context) string {
	// 尝试从多个可能的头中获取设备ID
	deviceHeaders := []string{
		"X-Device-ID",
		"Device-ID",
		"X-Client-ID",
		"Client-ID",
	}

	for _, header := range deviceHeaders {
		if deviceID := c.GetHeader(header); deviceID != "" {
			return strings.TrimSpace(deviceID)
		}
	}

	// 尝试从查询参数获取
	if deviceID := c.Query("device_id"); deviceID != "" {
		return strings.TrimSpace(deviceID)
	}

	return ""
}

// IsIPv4 检查IP地址是否为IPv4
func IsIPv4(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}
	return parsedIP.To4() != nil
}

// IsIPv6 检查IP地址是否为IPv6
func IsIPv6(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}
	return parsedIP.To4() == nil
}

// IsPrivateIP 检查IP地址是否为私有地址
func IsPrivateIP(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}

	// IPv4私有地址范围
	privateIPv4Ranges := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8", // 回环地址
	}

	for _, cidrRange := range privateIPv4Ranges {
		_, cidr, err := net.ParseCIDR(cidrRange)
		if err != nil {
			continue
		}
		if cidr.Contains(parsedIP) {
			return true
		}
	}

	// IPv6私有地址
	if parsedIP.To4() == nil {
		// IPv6回环地址
		if parsedIP.IsLoopback() {
			return true
		}
		// IPv6唯一本地地址 (fc00::/7)
		if len(parsedIP) >= 1 && (parsedIP[0]&0xfe) == 0xfc {
			return true
		}
		// IPv6链路本地地址 (fe80::/10)
		if len(parsedIP) >= 2 && parsedIP[0] == 0xfe && (parsedIP[1]&0xc0) == 0x80 {
			return true
		}
	}

	return false
}

// GetClientInfoFromContext 从Gin上下文中获取已设置的客户端信息
// 如果上下文中没有设置，则实时提取
func GetClientInfoFromContext(c *gin.Context) ClientInfo {
	// 尝试从上下文获取已设置的客户端信息
	if clientInfo := GetClientInfo(c); clientInfo.IPAddress != "" || clientInfo.UserAgent != "" {
		return clientInfo
	}

	// 如果上下文中没有，实时提取并设置到上下文
	clientInfo := ExtractClientInfo(c)
	SetClientInfo(c, clientInfo)
	return clientInfo
}

// ValidateClientInfo 验证客户端信息的有效性
func ValidateClientInfo(clientInfo ClientInfo) error {
	if clientInfo.IPAddress == "" {
		return nil // IP地址可以为空
	}

	// 验证IP地址格式
	if net.ParseIP(clientInfo.IPAddress) == nil {
		return &ClientInfoError{
			Type:    "invalid_ip",
			Message: "无效的IP地址格式",
			Field:   "ip_address",
			Value:   clientInfo.IPAddress,
		}
	}

	return nil
}

// ClientInfoError 客户端信息错误
type ClientInfoError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Field   string `json:"field"`
	Value   string `json:"value"`
}

// Error 实现error接口
func (e *ClientInfoError) Error() string {
	return e.Message
}

// ClientInfoMiddleware 客户端信息提取中间件
func ClientInfoMiddleware() gin.HandlerFunc {
	return ClientInfoMiddlewareWithConfig(DefaultTrustedProxyConfig)
}

// ClientInfoMiddlewareWithConfig 使用指定配置的客户端信息提取中间件
func ClientInfoMiddlewareWithConfig(config *TrustedProxyConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		clientInfo := ExtractClientInfoWithConfig(c, config)
		SetClientInfo(c, clientInfo)
		c.Next()
	}
}
