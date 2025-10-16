package http

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"moeserver/shared/infrastructure/container"
	"moeserver/shared/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// Config 配置接口
type Config interface {
	GetString(key string) string
	GetInt(key string) int
	GetDuration(key string) time.Duration
}

// Server HTTP服务器接口
type Server interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	RegisterRoutes(routeRegistrar RouteRegistrar)
	GetEngine() *gin.Engine
}

// RouteRegistrar 路由注册器接口
type RouteRegistrar interface {
	RegisterRoutes(router *gin.RouterGroup)
}

// DefaultServer 默认HTTP服务器实现
type DefaultServer struct {
	engine     *gin.Engine
	server     *http.Server
	logger     logging.Logger
	config     ServerConfig
	registrars []RouteRegistrar
	running    bool
}

// ServerConfig 服务器配置
type ServerConfig struct {
	Host         string
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
	Mode         string // gin.ReleaseMode, gin.DebugMode, gin.TestMode
}

// NewServer 创建新的HTTP服务器
func NewServer(config ServerConfig, logger logging.Logger) *DefaultServer {
	// 设置默认值
	if config.ReadTimeout == 0 {
		config.ReadTimeout = 30 * time.Second
	}
	if config.WriteTimeout == 0 {
		config.WriteTimeout = 30 * time.Second
	}
	if config.IdleTimeout == 0 {
		config.IdleTimeout = 60 * time.Second
	}
	if config.Mode == "" {
		config.Mode = gin.ReleaseMode
	}
	if config.Host == "" {
		config.Host = "0.0.0.0"
	}
	if config.Port == 0 {
		config.Port = 8080
	}

	// 设置Gin模式
	gin.SetMode(config.Mode)

	engine := gin.New()

	// 添加基础中间件
	engine.Use(gin.Logger())
	engine.Use(gin.Recovery())

	return &DefaultServer{
		engine:     engine,
		logger:     logger,
		config:     config,
		registrars: make([]RouteRegistrar, 0),
		running:    false,
	}
}

// RegisterRoutes 注册路由
func (s *DefaultServer) RegisterRoutes(routeRegistrar RouteRegistrar) {
	s.registrars = append(s.registrars, routeRegistrar)
}

// GetEngine 获取Gin引擎
func (s *DefaultServer) GetEngine() *gin.Engine {
	return s.engine
}

// Start 启动服务器
func (s *DefaultServer) Start(ctx context.Context) error {
	if s.running {
		return fmt.Errorf("server is already running")
	}

	// 注册所有路由
	s.setupRoutes()

	// 创建HTTP服务器
	addr := fmt.Sprintf("%s:%d", s.config.Host, s.config.Port)
	s.server = &http.Server{
		Addr:         addr,
		Handler:      s.engine,
		ReadTimeout:  s.config.ReadTimeout,
		WriteTimeout: s.config.WriteTimeout,
		IdleTimeout:  s.config.IdleTimeout,
	}

	s.logger.Info("Starting HTTP server",
		logging.NewField("address", addr),
		logging.NewField("mode", s.config.Mode),
	)

	// 在goroutine中启动服务器
	go func() {
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.logger.Error("HTTP server failed", logging.NewField("error", err.Error()))
		}
	}()

	s.running = true
	s.logger.Info("HTTP server started successfully", logging.NewField("address", addr))
	return nil
}

// Stop 停止服务器
func (s *DefaultServer) Stop(ctx context.Context) error {
	if !s.running {
		return nil
	}

	s.logger.Info("Stopping HTTP server...")

	if s.server != nil {
		if err := s.server.Shutdown(ctx); err != nil {
			s.logger.Error("Failed to shutdown HTTP server gracefully", logging.NewField("error", err.Error()))
			return err
		}
	}

	s.running = false
	s.logger.Info("HTTP server stopped successfully")
	return nil
}

// setupRoutes 设置路由
func (s *DefaultServer) setupRoutes() {
	// 创建API路由组
	api := s.engine.Group("/api/v1")

	// 注册所有路由
	for _, registrar := range s.registrars {
		registrar.RegisterRoutes(api)
	}

	s.logger.Info("Routes registered successfully",
		logging.NewField("registrars_count", len(s.registrars)),
	)
}

// HTTPServiceProvider HTTP服务提供者
type HTTPServiceProvider struct {
	container container.Container
}

// NewHTTPServiceProvider 创建HTTP服务提供者
func NewHTTPServiceProvider() *HTTPServiceProvider {
	return &HTTPServiceProvider{}
}

// Register 注册服务
func (p *HTTPServiceProvider) Register(cont container.Container) error {
	p.container = cont

	// 注册HTTP服务器配置
	err := cont.RegisterSingleton("http_server_config", func(config Config) ServerConfig {
		return ServerConfig{
			Host:         config.GetString("http.host"),
			Port:         config.GetInt("http.port"),
			ReadTimeout:  config.GetDuration("http.read_timeout"),
			WriteTimeout: config.GetDuration("http.write_timeout"),
			IdleTimeout:  config.GetDuration("http.idle_timeout"),
			Mode:         config.GetString("http.mode"),
		}
	})
	if err != nil {
		return fmt.Errorf("failed to register HTTP server config: %w", err)
	}

	// 注册HTTP服务器
	err = cont.RegisterSingleton("http_server", func(
		config ServerConfig,
		logger logging.Logger,
	) Server {
		return NewServer(config, logger)
	})
	if err != nil {
		return fmt.Errorf("failed to register HTTP server: %w", err)
	}

	return nil
}

// Boot 启动服务
func (p *HTTPServiceProvider) Boot(cont container.Container) error {
	return nil
}
