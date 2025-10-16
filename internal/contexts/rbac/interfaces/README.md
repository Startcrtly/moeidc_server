# RBAC Context - Interfaces Layer

RBAC上下文的接口层，提供HTTP API接口和权限验证中间件。

## 组件说明

### HTTP处理器

#### RBACHandler
主要的RBAC HTTP处理器，提供以下功能：

**权限验证相关接口：**
- `GET /rbac/users/{user_id}/permissions/check` - 检查用户权限
- `GET /rbac/users/{user_id}/permissions` - 获取用户权限列表
- `GET /rbac/users/{user_id}/access/validate` - 验证API访问权限

**角色管理相关接口：**
- `POST /rbac/roles` - 创建角色
- `GET /rbac/roles` - 获取角色列表
- `GET /rbac/roles/{id}` - 获取角色信息
- `PUT /rbac/roles/{id}` - 更新角色信息
- `DELETE /rbac/roles/{id}` - 删除角色

**权限管理相关接口：**
- `POST /rbac/permissions` - 创建权限
- `GET /rbac/permissions` - 获取权限列表
- `GET /rbac/permissions/{id}` - 获取权限信息
- `PUT /rbac/permissions/{id}` - 更新权限信息
- `DELETE /rbac/permissions/{id}` - 删除权限

**用户角色管理相关接口：**
- `POST /rbac/user-roles/assign` - 分配角色给用户
- `POST /rbac/user-roles/remove` - 从用户移除角色
- `GET /rbac/users/{user_id}/roles` - 获取用户角色
- `GET /rbac/roles/{role_id}/users` - 获取角色用户

**缓存管理相关接口：**
- `DELETE /rbac/cache/users/{user_id}/permissions` - 清除用户权限缓存
- `DELETE /rbac/cache/roles/{role_id}/permissions` - 清除角色权限缓存
- `POST /rbac/cache/warmup` - 预热权限缓存
- `GET /rbac/cache/stats` - 获取缓存统计信息

### 权限验证中间件

#### PermissionMiddleware
提供多种权限验证中间件：

- `RequirePermission(permission)` - 要求特定权限
- `RequireAnyPermission(permissions...)` - 要求任意一个权限
- `RequireAllPermissions(permissions...)` - 要求所有权限
- `RequireResourcePermission(resource, action)` - 要求资源权限

### 基础组件

#### BaseHandler
提供通用的HTTP处理功能：
- 请求参数绑定和验证
- 错误处理
- 响应格式化

#### ResponseFormatter
统一的API响应格式化器：
- 成功响应格式化
- 错误响应格式化
- 分页响应格式化

#### RequestValidator
请求参数验证器：
- 结构体验证
- 自定义验证规则
- 错误消息格式化

### 路由配置

#### RBACRoutes
RBAC路由配置，包含：
- 受保护的API路由（需要权限验证）
- 公共API路由（不需要权限验证）
- 权限中间件配置

### 服务提供者

#### RBACInterfacesServiceProvider
RBAC接口层服务提供者，负责：
- 组件初始化和依赖注入
- 路由注册
- 中间件配置
- 服务生命周期管理

## 权限设计

### 权限代码格式
权限代码采用 `resource:action` 格式，例如：
- `rbac:role:create` - 创建角色权限
- `rbac:role:read` - 读取角色权限
- `rbac:role:update` - 更新角色权限
- `rbac:role:delete` - 删除角色权限
- `rbac:permission:create` - 创建权限权限
- `rbac:user-role:assign` - 分配用户角色权限
- `rbac:cache:manage` - 缓存管理权限

### 权限验证流程
1. 从请求上下文或头部获取用户ID
2. 调用RBAC应用服务验证权限
3. 根据验证结果允许或拒绝请求
4. 记录权限验证日志

## 使用示例

### 注册路由
```go
// 创建服务提供者
provider := interfaces.NewRBACInterfacesServiceProvider(logger, rbacService)

// 注册受保护的路由
provider.RegisterRoutes(apiV1Group)

// 注册公共路由
provider.RegisterPublicRoutes(publicGroup)
```

### 使用权限中间件
```go
// 获取权限中间件
permissionMiddleware := provider.GetPermissionMiddleware()

// 在路由中使用
router.GET("/protected", 
    permissionMiddleware.RequirePermission("some:permission"),
    handler.SomeProtectedEndpoint)
```

### API调用示例
```bash
# 检查用户权限
curl -X GET "/api/v1/rbac/users/user123/permissions/check?permission=rbac:role:create" \
  -H "Authorization: Bearer <token>"

# 创建角色
curl -X POST "/api/v1/rbac/roles" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <token>" \
  -d '{
    "name": "管理员",
    "description": "系统管理员角色",
    "permissions": ["rbac:role:create", "rbac:role:read"]
  }'

# 分配角色给用户
curl -X POST "/api/v1/rbac/user-roles/assign" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <token>" \
  -d '{
    "user_id": "user123",
    "role_id": "role456",
    "assigned_by": "admin789"
  }'
```

## 错误处理

接口层统一处理以下错误类型：
- 验证错误 (400 Bad Request)
- 未授权错误 (401 Unauthorized)
- 权限不足错误 (403 Forbidden)
- 资源未找到错误 (404 Not Found)
- 资源冲突错误 (409 Conflict)
- 内部服务器错误 (500 Internal Server Error)

## 日志记录

接口层记录以下日志：
- HTTP请求和响应日志
- 权限验证日志
- 错误处理日志
- 性能监控日志

## 安全考虑

1. **权限验证**：所有敏感操作都需要相应权限
2. **输入验证**：严格验证所有输入参数
3. **错误信息**：避免泄露敏感信息
4. **审计日志**：记录所有权限相关操作
5. **CORS配置**：适当配置跨域访问策略