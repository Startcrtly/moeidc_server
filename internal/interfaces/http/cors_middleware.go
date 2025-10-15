package http

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// CORSConfig CORS配置
type CORSConfig struct {
	AllowOrigins     []string      // 允许的源
	AllowMethods     []string      // 允许的方法
	AllowHeaders     []string      // 允许的头部
	ExposeHeaders    []string      // 暴露的头部
	AllowCredentials bool          // 是否允许凭证
	MaxAge           time.Duration // 预检请求缓存时间
}

// DefaultCORSConfig 默认CORS配置
func DefaultCORSConfig() *CORSConfig {
	// 从环境变量获取允许的源，如果没有则使用默认值
	var allowOrigins []string
	
	// 检查环境变量CORS_ALLOW_ORIGINS
	if corsOrigins := os.Getenv("CORS_ALLOW_ORIGINS"); corsOrigins != "" {
		origins := strings.Split(corsOrigins, ",")
		for i, origin := range origins {
			origins[i] = strings.TrimSpace(origin)
		}
		allowOrigins = origins
	} else {
		// 如果没有设置CORS_ALLOW_ORIGINS，检查FRONTEND_URL
		if frontendURL := os.Getenv("FRONTEND_URL"); frontendURL != "" {
			allowOrigins = []string{frontendURL}
		} else {
			// 默认开发环境地址
			allowOrigins = []string{"http://localhost:5173", "http://localhost:8080"}
		}
	}

	return &CORSConfig{
		AllowOrigins: allowOrigins,
		AllowMethods: []string{
			http.MethodGet,
			http.MethodPost,
			http.MethodPut,
			http.MethodPatch,
			http.MethodDelete,
			http.MethodHead,
			http.MethodOptions,
		},
		AllowHeaders: []string{
			"Origin",
			"Content-Length",
			"Content-Type",
			"Authorization",
			"X-Requested-With",
			"X-Request-ID",
			"Accept",
			"Cache-Control",
			"X-Session-ID",  // 添加会话ID头部
		},
		ExposeHeaders: []string{
			"X-Total-Count",
			"X-Page",
			"X-Page-Size",
			"X-Total-Pages",
			"X-Request-ID",
			"Set-Cookie",        // 关键：允许移动端访问Set-Cookie头部
		},
		AllowCredentials: true, // 允许携带Cookie
		MaxAge:           12 * time.Hour,
	}
}

// CORSMiddleware CORS中间件
type CORSMiddleware struct {
	config *CORSConfig
}

// NewCORSMiddleware 创建CORS中间件
func NewCORSMiddleware(config *CORSConfig) *CORSMiddleware {
	if config == nil {
		config = DefaultCORSConfig()
	}
	return &CORSMiddleware{
		config: config,
	}
}

// Handler CORS处理器
func (m *CORSMiddleware) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")
		userAgent := c.Request.Header.Get("User-Agent")

		// 特殊处理QQ内置浏览器
		isQQ := m.isQQBrowser(userAgent)
		
		// 检查是否允许该源
		originAllowed := m.isOriginAllowed(origin)
		
		// 对于QQ内置浏览器，如果origin为空或不匹配，尝试特殊处理
		if isQQ && !originAllowed {
			// QQ内置浏览器可能不发送正确的Origin头，或者使用特殊的Origin
			// 在这种情况下，我们允许请求但不设置CORS头部
			// 或者根据Referer头部来判断
			referer := c.Request.Header.Get("Referer")
			if referer != "" {
				// 从Referer中提取origin
				if strings.HasPrefix(referer, "https://demo.moeserver.net") ||
				   strings.HasPrefix(referer, "https://beian.moecloudapi.cn") {
					originAllowed = true
					origin = "https://demo.moeserver.net" // 使用默认的前端域名
				}
			}
		}

		if originAllowed {
			c.Header("Access-Control-Allow-Origin", origin)

			// 当允许凭证时，不能使用通配符
			if m.config.AllowCredentials {
				c.Header("Access-Control-Allow-Credentials", "true")
			}
		}

		// 设置允许的方法
		if len(m.config.AllowMethods) > 0 {
			c.Header("Access-Control-Allow-Methods", strings.Join(m.config.AllowMethods, ", "))
		}

		// 设置允许的头部
		if len(m.config.AllowHeaders) > 0 {
			c.Header("Access-Control-Allow-Headers", strings.Join(m.config.AllowHeaders, ", "))
		}

		// 设置暴露的头部
		if len(m.config.ExposeHeaders) > 0 {
			c.Header("Access-Control-Expose-Headers", strings.Join(m.config.ExposeHeaders, ", "))
		}

		// 设置预检请求缓存时间
		if m.config.MaxAge > 0 {
			c.Header("Access-Control-Max-Age", fmt.Sprintf("%d", int(m.config.MaxAge.Seconds())))
		}

		// 处理预检请求
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

// isOriginAllowed 检查源是否被允许
func (m *CORSMiddleware) isOriginAllowed(origin string) bool {
	if origin == "" {
		return false
	}

	for _, allowedOrigin := range m.config.AllowOrigins {
		if allowedOrigin == "*" {
			return true
		}
		if allowedOrigin == origin {
			return true
		}
		// 支持通配符匹配
		if strings.HasSuffix(allowedOrigin, "*") {
			prefix := strings.TrimSuffix(allowedOrigin, "*")
			if strings.HasPrefix(origin, prefix) {
				return true
			}
		}
	}

	return false
}

// isQQBrowser 检查是否为QQ内置浏览器
func (m *CORSMiddleware) isQQBrowser(userAgent string) bool {
	if userAgent == "" {
		return false
	}
	
	userAgent = strings.ToLower(userAgent)
	// QQ内置浏览器的User-Agent特征
	qqBrowserPatterns := []string{
		"qq/",           // QQ客户端内置浏览器
		"qqbrowser",     // QQ浏览器
		"mqqbrowser",    // 手机QQ浏览器
		"qzone/",        // QQ空间
	}
	
	for _, pattern := range qqBrowserPatterns {
		if strings.Contains(userAgent, pattern) {
			return true
		}
	}
	
	return false
}