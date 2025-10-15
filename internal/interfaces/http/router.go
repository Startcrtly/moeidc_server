package http

import (
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// Router 路由器
type Router struct {
	engine *gin.Engine
	logger logging.Logger
}

// NewRouter 创建新的路由器
func NewRouter(engine *gin.Engine, logger logging.Logger) *Router {
	return &Router{
		engine: engine,
		logger: logger,
	}
}

// Group 创建路由组
func (r *Router) Group(relativePath string, handlers ...gin.HandlerFunc) *RouterGroup {
	group := r.engine.Group(relativePath, handlers...)
	return &RouterGroup{
		group:  group,
		logger: r.logger,
	}
}

// RouterGroup 路由组包装器
type RouterGroup struct {
	group  *gin.RouterGroup
	logger logging.Logger
}

// Group 创建子路由组
func (rg *RouterGroup) Group(relativePath string, handlers ...gin.HandlerFunc) *RouterGroup {
	group := rg.group.Group(relativePath, handlers...)
	return &RouterGroup{
		group:  group,
		logger: rg.logger,
	}
}

// GET 注册GET路由
func (rg *RouterGroup) GET(relativePath string, handlers ...gin.HandlerFunc) {
	rg.group.GET(relativePath, handlers...)
}

// POST 注册POST路由
func (rg *RouterGroup) POST(relativePath string, handlers ...gin.HandlerFunc) {
	rg.group.POST(relativePath, handlers...)
}

// PUT 注册PUT路由
func (rg *RouterGroup) PUT(relativePath string, handlers ...gin.HandlerFunc) {
	rg.group.PUT(relativePath, handlers...)
}

// DELETE 注册DELETE路由
func (rg *RouterGroup) DELETE(relativePath string, handlers ...gin.HandlerFunc) {
	rg.group.DELETE(relativePath, handlers...)
}

// PATCH 注册PATCH路由
func (rg *RouterGroup) PATCH(relativePath string, handlers ...gin.HandlerFunc) {
	rg.group.PATCH(relativePath, handlers...)
}

// OPTIONS 注册OPTIONS路由
func (rg *RouterGroup) OPTIONS(relativePath string, handlers ...gin.HandlerFunc) {
	rg.group.OPTIONS(relativePath, handlers...)
}

// HEAD 注册HEAD路由
func (rg *RouterGroup) HEAD(relativePath string, handlers ...gin.HandlerFunc) {
	rg.group.HEAD(relativePath, handlers...)
}

// Use 添加中间件
func (rg *RouterGroup) Use(middleware ...gin.HandlerFunc) {
	rg.group.Use(middleware...)
}

// RouteInfo 路由信息
type RouteInfo struct {
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Handler     string   `json:"handler"`
	Middlewares []string `json:"middlewares,omitempty"`
}

// GetRoutes 获取所有路由信息
func (r *Router) GetRoutes() []RouteInfo {
	routes := r.engine.Routes()
	var routeInfos []RouteInfo

	for _, route := range routes {
		routeInfos = append(routeInfos, RouteInfo{
			Method:  route.Method,
			Path:    route.Path,
			Handler: route.Handler,
		})
	}

	return routeInfos
}

// VersionedRouter 版本化路由器
type VersionedRouter struct {
	router   *Router
	versions map[string]*RouterGroup
}

// NewVersionedRouter 创建版本化路由器
func NewVersionedRouter(router *Router) *VersionedRouter {
	return &VersionedRouter{
		router:   router,
		versions: make(map[string]*RouterGroup),
	}
}

// Version 创建版本路由组
func (vr *VersionedRouter) Version(version string) *RouterGroup {
	if group, exists := vr.versions[version]; exists {
		return group
	}

	group := vr.router.Group("/api/" + version)
	vr.versions[version] = group

	return group
}

// GetVersions 获取所有版本
func (vr *VersionedRouter) GetVersions() []string {
	var versions []string
	for version := range vr.versions {
		versions = append(versions, version)
	}
	return versions
}
