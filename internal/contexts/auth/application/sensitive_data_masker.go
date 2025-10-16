package application

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// SensitiveDataMasker 敏感数据脱敏器
type SensitiveDataMasker struct{}

// NewSensitiveDataMasker 创建敏感数据脱敏器
func NewSensitiveDataMasker() *SensitiveDataMasker {
	return &SensitiveDataMasker{}
}

// MaskEmail 脱敏邮箱地址
// 示例: user@example.com -> u***@e***.com
func (m *SensitiveDataMasker) MaskEmail(email string) string {
	if email == "" {
		return ""
	}

	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return "***@***.***"
	}

	localPart := parts[0]
	domainPart := parts[1]

	// 脱敏本地部分
	maskedLocal := m.maskString(localPart, 1, 0)

	// 脱敏域名部分
	domainParts := strings.Split(domainPart, ".")
	if len(domainParts) >= 2 {
		maskedDomain := m.maskString(domainParts[0], 1, 0)
		for i := 1; i < len(domainParts); i++ {
			maskedDomain += "." + domainParts[i]
		}
		domainPart = maskedDomain
	} else {
		domainPart = m.maskString(domainPart, 1, 0)
	}

	return maskedLocal + "@" + domainPart
}

// MaskUsername 脱敏用户名
// 示例: username123 -> u***e123
func (m *SensitiveDataMasker) MaskUsername(username string) string {
	if username == "" {
		return ""
	}

	return m.maskString(username, 1, 3)
}

// MaskToken 脱敏令牌
// 只显示前4位和后4位
func (m *SensitiveDataMasker) MaskToken(token string) string {
	if token == "" {
		return ""
	}

	if len(token) <= 8 {
		return "****"
	}

	return token[:4] + "****" + token[len(token)-4:]
}

// MaskPassword 脱敏密码（完全隐藏）
func (m *SensitiveDataMasker) MaskPassword(password string) string {
	if password == "" {
		return ""
	}

	return "****"
}

// MaskIPAddress 脱敏IP地址
// 示例: 
// IPv4: 192.168.1.100 -> 192.168.*.***
// IPv6: 2001:0db8:85a3:0000:0000:8a2e:0370:7334 -> 2001:0db8:****:****:****:****:****:****
func (m *SensitiveDataMasker) MaskIPAddress(ip string) string {
	if ip == "" {
		return ""
	}

	// 去除可能的端口号
	cleanIP := m.extractIPFromAddress(ip)

	// IPv4 地址脱敏
	if m.isIPv4(cleanIP) {
		return m.maskIPv4(cleanIP)
	}

	// IPv6 地址脱敏
	if m.isIPv6(cleanIP) {
		return m.maskIPv6(cleanIP)
	}

	// 其他情况
	return m.maskString(ip, 2, 2)
}

// extractIPFromAddress 从地址中提取IP（去除端口号）
func (m *SensitiveDataMasker) extractIPFromAddress(address string) string {
	// 处理 IPv6 地址带端口的情况: [2001:db8::1]:8080
	if strings.HasPrefix(address, "[") && strings.Contains(address, "]:") {
		endBracket := strings.Index(address, "]:")
		if endBracket > 0 {
			return address[1:endBracket]
		}
	}

	// 处理 IPv4 地址带端口的情况: 192.168.1.1:8080
	if strings.Contains(address, ":") && !strings.Contains(address, "::") {
		parts := strings.Split(address, ":")
		if len(parts) == 2 && m.isIPv4(parts[0]) {
			return parts[0]
		}
	}

	return address
}

// isIPv4 检查是否为IPv4地址
func (m *SensitiveDataMasker) isIPv4(ip string) bool {
	ipv4Regex := regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$`)
	if !ipv4Regex.MatchString(ip) {
		return false
	}

	// 验证每个数字段是否在有效范围内
	parts := strings.Split(ip, ".")
	for _, part := range parts {
		if num, err := strconv.Atoi(part); err != nil || num < 0 || num > 255 {
			return false
		}
	}
	return true
}

// isIPv6 检查是否为IPv6地址
func (m *SensitiveDataMasker) isIPv6(ip string) bool {
	// 基本格式检查
	if !strings.Contains(ip, ":") {
		return false
	}

	// 使用Go标准库验证IPv6格式
	parsedIP := net.ParseIP(ip)
	return parsedIP != nil && parsedIP.To4() == nil
}

// maskIPv4 脱敏IPv4地址
func (m *SensitiveDataMasker) maskIPv4(ip string) string {
	parts := strings.Split(ip, ".")
	if len(parts) == 4 {
		return parts[0] + "." + parts[1] + ".***.***"
	}
	return m.maskString(ip, 2, 2)
}

// maskIPv6 脱敏IPv6地址
func (m *SensitiveDataMasker) maskIPv6(ip string) string {
	// 处理IPv6地址的各种格式
	
	// 检查是否包含IPv4映射 (::ffff:192.168.1.1)
	if strings.Contains(strings.ToLower(ip), "::ffff:") {
		return m.maskIPv6WithIPv4Mapping(ip)
	}

	// 标准化IPv6地址（展开压缩格式）
	expandedIP := m.expandIPv6(ip)
	if expandedIP == "" {
		// 如果无法展开，使用简单脱敏
		return m.maskIPv6Simple(ip)
	}

	// 对展开的IPv6地址进行脱敏
	parts := strings.Split(expandedIP, ":")
	if len(parts) == 8 {
		// 保留前两段，其余用****替换
		return parts[0] + ":" + parts[1] + ":****:****:****:****:****:****"
	}

	return m.maskIPv6Simple(ip)
}

// maskIPv6Simple 简单的IPv6脱敏方法
func (m *SensitiveDataMasker) maskIPv6Simple(ip string) string {
	parts := strings.Split(ip, ":")
	if len(parts) >= 2 {
		// 保留前两段
		result := parts[0] + ":" + parts[1]
		// 添加脱敏部分
		for i := 2; i < len(parts); i++ {
			result += ":****"
		}
		return result
	}
	return m.maskString(ip, 2, 2)
}

// maskIPv6WithIPv4Mapping 处理包含IPv4映射的IPv6地址
func (m *SensitiveDataMasker) maskIPv6WithIPv4Mapping(ip string) string {
	// 例如: ::ffff:192.168.1.1 -> ::ffff:192.168.***.***
	lowerIP := strings.ToLower(ip)
	ffff_index := strings.Index(lowerIP, "::ffff:")
	if ffff_index >= 0 {
		prefix := ip[:ffff_index+7] // 包含 "::ffff:"
		ipv4Part := ip[ffff_index+7:]
		if m.isIPv4(ipv4Part) {
			return prefix + m.maskIPv4(ipv4Part)
		}
	}
	return m.maskIPv6Simple(ip)
}

// expandIPv6 展开IPv6地址的压缩格式
func (m *SensitiveDataMasker) expandIPv6(ip string) string {
	// 使用Go标准库解析和格式化IPv6地址
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil || parsedIP.To4() != nil {
		return ""
	}

	// 转换为标准的16字节表示
	ipv6Bytes := parsedIP.To16()
	if ipv6Bytes == nil {
		return ""
	}

	// 构建完整的IPv6地址
	var parts []string
	for i := 0; i < 16; i += 2 {
		part := fmt.Sprintf("%02x%02x", ipv6Bytes[i], ipv6Bytes[i+1])
		parts = append(parts, part)
	}

	return strings.Join(parts, ":")
}

// MaskUserAgent 脱敏User-Agent
// 保留浏览器类型，隐藏版本信息
func (m *SensitiveDataMasker) MaskUserAgent(userAgent string) string {
	if userAgent == "" {
		return ""
	}

	// 如果太长，截断并脱敏
	if len(userAgent) > 100 {
		return userAgent[:50] + "****" + userAgent[len(userAgent)-10:]
	}

	// 简单的版本号脱敏
	versionRegex := regexp.MustCompile(`\d+\.\d+\.\d+`)
	masked := versionRegex.ReplaceAllString(userAgent, "*.*.* ")

	return masked
}

// MaskPhoneNumber 脱敏手机号码
// 示例: 13812345678 -> 138****5678
func (m *SensitiveDataMasker) MaskPhoneNumber(phone string) string {
	if phone == "" {
		return ""
	}

	// 移除非数字字符
	phoneRegex := regexp.MustCompile(`\D`)
	cleanPhone := phoneRegex.ReplaceAllString(phone, "")

	if len(cleanPhone) >= 7 {
		if len(cleanPhone) == 11 { // 中国手机号
			return cleanPhone[:3] + "****" + cleanPhone[7:]
		} else if len(cleanPhone) >= 10 { // 其他国家
			return cleanPhone[:3] + "****" + cleanPhone[len(cleanPhone)-4:]
		}
	}

	return m.maskString(phone, 2, 2)
}

// MaskIDCard 脱敏身份证号
// 示例: 110101199001011234 -> 110101****1234
func (m *SensitiveDataMasker) MaskIDCard(idCard string) string {
	if idCard == "" {
		return ""
	}

	if len(idCard) >= 10 {
		return idCard[:6] + "****" + idCard[len(idCard)-4:]
	}

	return "****"
}

// MaskBankCard 脱敏银行卡号
// 示例: 6222021234567890 -> 6222****7890
func (m *SensitiveDataMasker) MaskBankCard(cardNumber string) string {
	if cardNumber == "" {
		return ""
	}

	// 移除空格和其他分隔符
	cleanCard := regexp.MustCompile(`\s|-`).ReplaceAllString(cardNumber, "")

	if len(cleanCard) >= 8 {
		return cleanCard[:4] + "****" + cleanCard[len(cleanCard)-4:]
	}

	return "****"
}

// maskString 通用字符串脱敏方法
// prefixLen: 保留前缀长度
// suffixLen: 保留后缀长度
func (m *SensitiveDataMasker) maskString(str string, prefixLen, suffixLen int) string {
	if str == "" {
		return ""
	}

	strLen := len(str)

	// 如果字符串太短，直接返回星号
	if strLen <= prefixLen+suffixLen {
		return strings.Repeat("*", minInt(strLen, 4))
	}

	prefix := ""
	suffix := ""

	if prefixLen > 0 {
		prefix = str[:prefixLen]
	}

	if suffixLen > 0 {
		suffix = str[strLen-suffixLen:]
	}

	// 计算中间需要多少个星号
	maskLen := strLen - prefixLen - suffixLen
	if maskLen < 1 {
		maskLen = 4
	}

	return prefix + strings.Repeat("*", minInt(maskLen, 8)) + suffix
}

// minInt 返回两个整数中的较小值
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// MaskSensitiveFields 批量脱敏敏感字段
func (m *SensitiveDataMasker) MaskSensitiveFields(data map[string]interface{}) map[string]interface{} {
	masked := make(map[string]interface{})

	for key, value := range data {
		if strValue, ok := value.(string); ok {
			switch strings.ToLower(key) {
			case "password", "pwd", "passwd":
				masked[key] = m.MaskPassword(strValue)
			case "email", "email_address":
				masked[key] = m.MaskEmail(strValue)
			case "username", "user_name":
				masked[key] = m.MaskUsername(strValue)
			case "token", "access_token", "refresh_token", "jwt_token":
				masked[key] = m.MaskToken(strValue)
			case "phone", "phone_number", "mobile":
				masked[key] = m.MaskPhoneNumber(strValue)
			case "id_card", "identity_card", "ssn":
				masked[key] = m.MaskIDCard(strValue)
			case "bank_card", "card_number", "credit_card":
				masked[key] = m.MaskBankCard(strValue)
			case "ip", "ip_address", "client_ip":
				masked[key] = m.MaskIPAddress(strValue)
			case "user_agent":
				masked[key] = m.MaskUserAgent(strValue)
			default:
				// 对于其他字段，检查是否包含敏感关键词
				lowerKey := strings.ToLower(key)
				if strings.Contains(lowerKey, "secret") ||
					strings.Contains(lowerKey, "key") ||
					strings.Contains(lowerKey, "private") {
					masked[key] = "****"
				} else {
					masked[key] = value
				}
			}
		} else {
			masked[key] = value
		}
	}

	return masked
}
