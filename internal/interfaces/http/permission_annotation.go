package http

import (
	"fmt"
	"reflect"
	"strings"

	"moeserver/internal/application"
	"moeserver/internal/infrastructure/logging"

	"github.com/gin-gonic/gin"
)

// PermissionAnnotation 权限注解结构
type PermissionAnnotation struct {
	// 必需的权限（所有权限都必须满足）
	Required []string `json:"required"`

	// 任意权限（满足其中一个即可）
	AnyOf []string `json:"any_of"`

	// 所有权限（必须满足所有权限）
	AllOf []string `json:"all_of"`

	// 资源和操作（用于API访问控制）
	Resource string `json:"resource"`
	Action   string `json:"action"`

	// 权限要求列表
	Requirements []application.PermissionRequirement `json:"requirements"`

	// 是否启用角色降级检查
	AllowRoleFallback bool `json:"allow_role_fallback"`

	// 自定义错误消息
	ErrorMessage string `json:"error_message"`
}

// PermissionAnnotationParser 权限注解解析器
type PermissionAnnotationParser struct {
	logger logging.Logger
}

// NewPermissionAnnotationParser 创建权限注解解析器
func NewPermissionAnnotationParser(logger logging.Logger) *PermissionAnnotationParser {
	return &PermissionAnnotationParser{
		logger: logger,
	}
}

// ParseFromStruct 从结构体标签解析权限注解
func (p *PermissionAnnotationParser) ParseFromStruct(structType reflect.Type, methodName string) (*PermissionAnnotation, error) {
	method, exists := structType.MethodByName(methodName)
	if !exists {
		return nil, fmt.Errorf("method %s not found in struct %s", methodName, structType.Name())
	}

	return p.parseFromMethod(method)
}

// ParseFromFunction 从函数解析权限注解
func (p *PermissionAnnotationParser) ParseFromFunction(fn interface{}) (*PermissionAnnotation, error) {
	fnType := reflect.TypeOf(fn)
	if fnType.Kind() != reflect.Func {
		return nil, fmt.Errorf("expected function, got %s", fnType.Kind())
	}

	// 对于函数，我们需要其他方式来获取注解信息
	// 这里可以通过函数名或其他方式来映射权限
	return nil, fmt.Errorf("function annotation parsing not implemented")
}

// ParseFromString 从字符串解析权限注解
func (p *PermissionAnnotationParser) ParseFromString(annotationStr string) (*PermissionAnnotation, error) {
	annotation := &PermissionAnnotation{}

	// 解析格式：permission:"required=admin:users:read,admin:users:write;any_of=user:profile:read;resource=users;action=read"
	parts := strings.Split(annotationStr, ";")

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		keyValue := strings.SplitN(part, "=", 2)
		if len(keyValue) != 2 {
			continue
		}

		key := strings.TrimSpace(keyValue[0])
		value := strings.TrimSpace(keyValue[1])

		switch key {
		case "required":
			annotation.Required = p.parsePermissionList(value)
		case "any_of":
			annotation.AnyOf = p.parsePermissionList(value)
		case "all_of":
			annotation.AllOf = p.parsePermissionList(value)
		case "resource":
			annotation.Resource = value
		case "action":
			annotation.Action = value
		case "allow_role_fallback":
			annotation.AllowRoleFallback = strings.ToLower(value) == "true"
		case "error_message":
			annotation.ErrorMessage = value
		}
	}

	return annotation, nil
}

// parseFromMethod 从方法解析权限注解
func (p *PermissionAnnotationParser) parseFromMethod(method reflect.Method) (*PermissionAnnotation, error) {
	// Go语言中没有直接的注解支持，这里可以通过其他方式实现
	// 比如通过方法名约定、配置文件或者代码生成等方式
	return nil, fmt.Errorf("method annotation parsing not implemented")
}

// parsePermissionList 解析权限列表
func (p *PermissionAnnotationParser) parsePermissionList(value string) []string {
	if value == "" {
		return nil
	}

	permissions := strings.Split(value, ",")
	result := make([]string, 0, len(permissions))

	for _, perm := range permissions {
		perm = strings.TrimSpace(perm)
		if perm != "" {
			result = append(result, perm)
		}
	}

	return result
}

// PermissionDecorator 权限装饰器
type PermissionDecorator struct {
	permissionMiddleware *IntegratedPermissionMiddleware
	parser               *PermissionAnnotationParser
	logger               logging.Logger
}

// NewPermissionDecorator 创建权限装饰器
func NewPermissionDecorator(
	permissionMiddleware *IntegratedPermissionMiddleware,
	logger logging.Logger,
) *PermissionDecorator {
	return &PermissionDecorator{
		permissionMiddleware: permissionMiddleware,
		parser:               NewPermissionAnnotationParser(logger),
		logger:               logger,
	}
}

// WithPermission 权限装饰器函数
func (d *PermissionDecorator) WithPermission(annotation *PermissionAnnotation) func(gin.HandlerFunc) gin.HandlerFunc {
	return func(handler gin.HandlerFunc) gin.HandlerFunc {
		return func(c *gin.Context) {
			// 验证权限注解
			if err := d.validatePermissionAnnotation(c, annotation); err != nil {
				d.handlePermissionError(c, annotation, err)
				return
			}

			// 权限验证通过，执行原始处理器
			handler(c)
		}
	}
}

// WithPermissionString 基于字符串的权限装饰器
func (d *PermissionDecorator) WithPermissionString(annotationStr string) func(gin.HandlerFunc) gin.HandlerFunc {
	annotation, err := d.parser.ParseFromString(annotationStr)
	if err != nil {
		d.logger.Error("Failed to parse permission annotation",
			logging.NewField("annotation", annotationStr),
			logging.NewField("error", err.Error()))
		// 返回一个总是拒绝访问的装饰器
		return func(handler gin.HandlerFunc) gin.HandlerFunc {
			return func(c *gin.Context) {
				c.JSON(500, gin.H{"error": "Invalid permission annotation"})
				c.Abort()
			}
		}
	}

	return d.WithPermission(annotation)
}

// RequirePermissions 简化的权限装饰器
// 该装饰器要求用户必须拥有所有指定的权限才能访问受保护的资源
// 参数:
//   - permissions: 可变参数，表示用户必须拥有的权限列表
// 返回值:
//   - 返回一个装饰器函数，该函数接收一个处理函数并返回一个新的处理函数
// 注意:
//   - 如果权限列表为空或只包含空字符串，会记录警告并允许访问
//   - 权限检查是基于AND逻辑的，即用户必须拥有所有指定的权限
func (d *PermissionDecorator) RequirePermissions(permissions ...string) func(gin.HandlerFunc) gin.HandlerFunc {
	// 过滤空权限
	filtered := make([]string, 0, len(permissions))
	for _, perm := range permissions {
		if perm != "" {
			filtered = append(filtered, perm)
		}
	}
	
	// 如果没有有效权限，记录警告并返回直接通过的装饰器
	if len(filtered) == 0 {
		d.logger.Warn("RequirePermissions called with no valid permissions")
		return func(handler gin.HandlerFunc) gin.HandlerFunc {
			return func(c *gin.Context) {
				d.logger.Debug("Permission check bypassed - no permissions required")
				handler(c)
			}
		}
	}
	
	annotation := &PermissionAnnotation{
		Required: filtered,
	}
	return d.WithPermission(annotation)
}

// RequireAnyPermissions 任意权限装饰器
// 该装饰器要求用户必须拥有指定权限中的任意一个即可访问受保护的资源
// 参数:
//   - permissions: 可变参数，表示用户需要拥有的权限列表（满足其中一个即可）
// 返回值:
//   - 返回一个装饰器函数，该函数接收一个处理函数并返回一个新的处理函数
// 注意:
//   - 权限检查是基于OR逻辑的，即用户只需拥有其中一个指定的权限
//   - 如果权限列表为空，则等同于无权限要求
func (d *PermissionDecorator) RequireAnyPermissions(permissions ...string) func(gin.HandlerFunc) gin.HandlerFunc {
	annotation := &PermissionAnnotation{
		AnyOf: permissions,
	}
	return d.WithPermission(annotation)
}

// RequireAllPermissions 所有权限装饰器
// 该装饰器要求用户必须拥有所有指定的权限才能访问受保护的资源
// 参数:
//   - permissions: 可变参数，表示用户必须拥有的权限列表
// 返回值:
//   - 返回一个装饰器函数，该函数接收一个处理函数并返回一个新的处理函数
// 注意:
//   - 权限检查是基于AND逻辑的，即用户必须拥有所有指定的权限
//   - 如果权限列表为空，则等同于无权限要求
func (d *PermissionDecorator) RequireAllPermissions(permissions ...string) func(gin.HandlerFunc) gin.HandlerFunc {
	annotation := &PermissionAnnotation{
		AllOf: permissions,
	}
	return d.WithPermission(annotation)
}

// RequireAPIAccess API访问权限装饰器
// 该装饰器基于资源和操作对API访问进行权限控制
// 参数:
//   - resource: 资源标识符，表示要访问的资源类型
//   - action: 操作标识符，表示要执行的操作类型
// 返回值:
//   - 返回一个装饰器函数，该函数接收一个处理函数并返回一个新的处理函数
// 注意:
//   - 权限检查基于资源和操作的组合进行验证
//   - 如果resource或action为空字符串，则等同于无权限要求
func (d *PermissionDecorator) RequireAPIAccess(resource, action string) func(gin.HandlerFunc) gin.HandlerFunc {
	annotation := &PermissionAnnotation{
		Resource: resource,
		Action:   action,
	}
	return d.WithPermission(annotation)
}

// validatePermissionAnnotation 验证权限注解
func (d *PermissionDecorator) validatePermissionAnnotation(c *gin.Context, annotation *PermissionAnnotation) error {
	userInfo := d.getUserInfo(c)
	if userInfo == nil {
		return fmt.Errorf("user not authenticated")
	}

	ctx := c.Request.Context()

	// 验证必需权限
	if len(annotation.Required) > 0 {
		for _, permission := range annotation.Required {
			hasPermission, err := d.permissionMiddleware.HasPermission(c, permission)
			if err != nil {
				return fmt.Errorf("failed to check required permission %s: %w", permission, err)
			}
			if !hasPermission {
				return fmt.Errorf("missing required permission: %s", permission)
			}
		}
	}

	// 验证任意权限
	if len(annotation.AnyOf) > 0 {
		hasAnyPermission := false
		for _, permission := range annotation.AnyOf {
			hasPermission, err := d.permissionMiddleware.HasPermission(c, permission)
			if err != nil {
				d.logger.Warn("Failed to check any_of permission",
					logging.NewField("permission", permission),
					logging.NewField("error", err.Error()))
				continue
			}
			if hasPermission {
				hasAnyPermission = true
				break
			}
		}
		if !hasAnyPermission {
			return fmt.Errorf("missing any of required permissions: %s", strings.Join(annotation.AnyOf, ", "))
		}
	}

	// 验证所有权限
	if len(annotation.AllOf) > 0 {
		for _, permission := range annotation.AllOf {
			hasPermission, err := d.permissionMiddleware.HasPermission(c, permission)
			if err != nil {
				return fmt.Errorf("failed to check all_of permission %s: %w", permission, err)
			}
			if !hasPermission {
				return fmt.Errorf("missing all_of permission: %s", permission)
			}
		}
	}

	// 验证API访问权限
	if annotation.Resource != "" && annotation.Action != "" {
		err := d.permissionMiddleware.authService.ValidateAPIAccess(ctx, userInfo.ID, annotation.Resource, annotation.Action)
		if err != nil {
			return fmt.Errorf("API access denied for %s:%s: %w", annotation.Resource, annotation.Action, err)
		}
	}

	// 验证权限要求
	if len(annotation.Requirements) > 0 {
		hasPermissions, err := d.permissionMiddleware.authService.ValidatePermissionRequirements(ctx, userInfo.ID, annotation.Requirements)
		if err != nil {
			return fmt.Errorf("failed to validate permission requirements: %w", err)
		}
		if !hasPermissions {
			return fmt.Errorf("permission requirements not met")
		}
	}

	return nil
}

// handlePermissionError 处理权限错误
func (d *PermissionDecorator) handlePermissionError(c *gin.Context, annotation *PermissionAnnotation, err error) {
	userInfo := d.getUserInfo(c)
	userID := ""
	if userInfo != nil {
		userID = userInfo.ID
	}

	d.logger.Warn("Permission annotation validation failed",
		logging.NewField("error", err.Error()),
		logging.NewField("user_id", userID),
		logging.NewField("path", c.Request.URL.Path),
		logging.NewField("client_ip", c.ClientIP()))

	errorMessage := "权限不足"
	if annotation.ErrorMessage != "" {
		errorMessage = annotation.ErrorMessage
	}

	if userInfo == nil {
		c.JSON(401, gin.H{"error": "用户未认证"})
	} else {
		c.JSON(403, gin.H{"error": errorMessage})
	}
	c.Abort()
}

// getUserInfo 获取用户信息
func (d *PermissionDecorator) getUserInfo(c *gin.Context) *UserInfo {
	if userInfo, exists := c.Get("user_info"); exists {
		if info, ok := userInfo.(*UserInfo); ok {
			return info
		}
	}
	return nil
}

// PermissionRegistry 权限注册表
type PermissionRegistry struct {
	permissions map[string]*PermissionAnnotation
	logger      logging.Logger
}

// NewPermissionRegistry 创建权限注册表
func NewPermissionRegistry(logger logging.Logger) *PermissionRegistry {
	return &PermissionRegistry{
		permissions: make(map[string]*PermissionAnnotation),
		logger:      logger,
	}
}

// Register 注册权限注解
func (r *PermissionRegistry) Register(name string, annotation *PermissionAnnotation) error {
	if name == "" {
		return fmt.Errorf("permission name cannot be empty")
	}

	if annotation == nil {
		return fmt.Errorf("permission annotation cannot be nil")
	}

	r.permissions[name] = annotation

	r.logger.Info("Permission annotation registered",
		logging.NewField("name", name),
		logging.NewField("required", strings.Join(annotation.Required, ",")),
		logging.NewField("any_of", strings.Join(annotation.AnyOf, ",")),
		logging.NewField("all_of", strings.Join(annotation.AllOf, ",")))

	return nil
}

// Get 获取权限注解
func (r *PermissionRegistry) Get(name string) (*PermissionAnnotation, bool) {
	annotation, exists := r.permissions[name]
	return annotation, exists
}

// List 列出所有权限注解
func (r *PermissionRegistry) List() map[string]*PermissionAnnotation {
	result := make(map[string]*PermissionAnnotation)
	for name, annotation := range r.permissions {
		result[name] = annotation
	}
	return result
}

// Validate 验证所有注册的权限注解
func (r *PermissionRegistry) Validate() error {
	for name, annotation := range r.permissions {
		if err := r.validateAnnotation(name, annotation); err != nil {
			return fmt.Errorf("invalid permission annotation %s: %w", name, err)
		}
	}
	return nil
}

// validateAnnotation 验证单个权限注解
func (r *PermissionRegistry) validateAnnotation(name string, annotation *PermissionAnnotation) error {
	// 检查是否至少有一种权限验证方式
	hasPermissionCheck := len(annotation.Required) > 0 ||
		len(annotation.AnyOf) > 0 ||
		len(annotation.AllOf) > 0 ||
		(annotation.Resource != "" && annotation.Action != "") ||
		len(annotation.Requirements) > 0

	if !hasPermissionCheck {
		return fmt.Errorf("no permission checks defined")
	}

	// 验证权限格式
	allPermissions := append(append(annotation.Required, annotation.AnyOf...), annotation.AllOf...)
	for _, permission := range allPermissions {
		if permission == "" {
			return fmt.Errorf("empty permission found")
		}
		// 这里可以添加更多的权限格式验证
	}

	return nil
}
