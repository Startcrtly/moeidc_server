# TOTP安全功能和监控的RBAC权限集成

## 概述

本文档描述了TOTP双因子认证系统中安全功能和监控功能的RBAC权限集成实现。通过防腐层模式，确保了Auth上下文与RBAC上下文之间的解耦，同时提供了完整的权限控制机制。

## 架构设计

### 1. 防腐层架构

```
Auth Context                    RBAC Context
┌─────────────────┐            ┌──────────────────┐
│ TOTP Handlers   │            │ RBAC Application │
│                 │            │ Service          │
├─────────────────┤            ├──────────────────┤
│ Permission      │◄──────────►│ Permission       │
│ Helper          │            │ Validation       │
├─────────────────┤            ├──────────────────┤
│ RBAC Permission │            │ User Roles &     │
│ Adapter         │            │ Permissions      │
│ (Anti-Corruption│            │                  │
│ Layer)          │            │                  │
└─────────────────┘            └──────────────────┘
```

### 2. 核心组件

#### RBACPermissionAdapter (防腐层)
- **位置**: `contexts/auth/infrastructure/rbac_permission_adapter.go`
- **职责**: 将RBAC上下文的服务适配为Auth上下文的接口
- **特性**: 
  - 安全默认：当RBAC服务不可用时，默认拒绝权限
  - 错误隔离：RBAC服务错误不会影响Auth上下文的稳定性
  - 接口转换：统一Auth上下文的权限检查接口

#### RBACPermissionHelper (权限检查器)
- **位置**: `contexts/auth/interfaces/rbac_permission_helper.go`
- **职责**: 为HTTP处理器提供便捷的权限检查功能
- **特性**:
  - 中间件支持：提供Gin中间件进行权限检查
  - 多种检查模式：单权限、任意权限、全部权限
  - 降级处理：当RBAC不可用时，提供基础权限检查

## 权限定义

### TOTP相关权限常量

```go
// 基础TOTP权限
PermissionTOTPEnable  = "totp:enable"
PermissionTOTPDisable = "totp:disable"
PermissionTOTPView    = "totp:view"
PermissionTOTPManage  = "totp:manage"

// TOTP管理员权限
PermissionTOTPAdmin         = "totp:admin"
PermissionTOTPManageOthers  = "totp:manage_others"
PermissionTOTPViewOthers    = "totp:view_others"
PermissionTOTPForceDisable  = "totp:force_disable"

// TOTP安全权限
PermissionTOTPSecurity        = "totp:security"
PermissionTOTPSecurityView    = "totp:security:view"
PermissionTOTPSecurityManage  = "totp:security:manage"
PermissionTOTPSecurityAnalyze = "totp:security:analyze"
PermissionTOTPSecurityUnlock  = "totp:security:unlock"

// TOTP监控权限
PermissionTOTPMonitor      = "totp:monitor"
PermissionTOTPMonitorView  = "totp:monitor:view"
PermissionTOTPMonitorStats = "totp:monitor:stats"
PermissionTOTPMonitorReset = "totp:monitor:reset"

// 系统级权限
PermissionSystemAdmin = "system:admin"
PermissionSystemView  = "system:view"
```

## API端点权限映射

### 安全管理API

| 端点 | 权限要求 | 说明 |
|------|----------|------|
| `GET /api/v1/admin/totp/security/metrics` | `totp:security:view` \| `totp:admin` \| `system:admin` | 获取安全指标 |
| `GET /api/v1/admin/totp/security/lockout/{user_id}` | `totp:security:view` \| `totp:admin` \| `system:admin` | 获取用户锁定信息 |
| `POST /api/v1/admin/totp/security/unlock/{user_id}` | `totp:security:manage` \| `totp:admin` \| `system:admin` | 解锁用户账户 |
| `GET /api/v1/admin/totp/security/analyze/{user_id}` | `totp:security:view` \| `totp:admin` \| `system:admin` | 分析用户行为 |
| `GET /api/v1/admin/totp/security/suspicious/{user_id}` | `totp:security:view` \| `totp:admin` \| `system:admin` | 获取可疑活动 |
| `GET /api/v1/admin/totp/security/ip-analysis` | `totp:security:view` \| `totp:admin` \| `system:admin` | IP行为分析 |

### 监控管理API

| 端点 | 权限要求 | 说明 |
|------|----------|------|
| `GET /api/v1/admin/totp/monitoring/stats` | `totp:monitor:view` \| `totp:admin` \| `system:admin` | 获取运行时统计 |
| `GET /api/v1/admin/totp/monitoring/usage` | `totp:monitor:view` \| `totp:admin` \| `system:admin` | 获取使用统计 |
| `GET /api/v1/admin/totp/monitoring/success-rate` | `totp:monitor:view` \| `totp:admin` \| `system:admin` | 获取成功率指标 |
| `GET /api/v1/admin/totp/monitoring/security-report` | `totp:monitor:view` \| `totp:admin` \| `system:admin` | 生成安全报告 |
| `GET /api/v1/admin/totp/monitoring/metrics` | `totp:monitor:view` \| `totp:admin` \| `system:admin` | Prometheus指标 |
| `POST /api/v1/admin/totp/monitoring/reset-stats` | `totp:monitor:reset` \| `totp:admin` \| `system:admin` | 重置统计数据 |
| `GET /api/v1/admin/totp/monitoring/user/{user_id}` | `totp:monitor:view` \| `totp:admin` \| `system:admin` | 获取用户统计 |
| `GET /api/v1/admin/totp/monitoring/health` | `totp:monitor:view` \| `totp:admin` \| `system:admin` | 系统健康检查 |

## 权限检查流程

### 1. 标准权限检查流程

```mermaid
sequenceDiagram
    participant Handler as HTTP Handler
    participant Helper as Permission Helper
    participant Adapter as RBAC Adapter
    participant RBAC as RBAC Service

    Handler->>Helper: checkSecurityPermission()
    Helper->>Adapter: CheckAnyPermission()
    Adapter->>RBAC: ValidateUserPermission()
    RBAC-->>Adapter: PermissionValidationResult
    Adapter-->>Helper: bool, error
    Helper-->>Handler: bool (with HTTP response)
```

### 2. 降级处理流程

```mermaid
sequenceDiagram
    participant Handler as HTTP Handler
    participant Helper as Permission Helper
    participant Basic as Basic Check

    Handler->>Helper: checkSecurityPermission()
    Note over Helper: RBAC Service unavailable
    Helper->>Basic: checkBasicAdminPermission()
    Basic->>Basic: Check JWT roles
    Basic-->>Helper: bool
    Helper-->>Handler: bool (with HTTP response)
```

## 安全特性

### 1. 安全默认原则
- 当RBAC服务不可用时，默认拒绝所有权限请求
- 确保系统在部分组件故障时仍能保持安全

### 2. 错误隔离
- RBAC服务的错误不会导致Auth服务崩溃
- 提供降级机制，确保基本功能可用

### 3. 审计日志
- 所有权限检查都会记录审计日志
- 包含用户ID、权限、检查结果、时间戳等信息

### 4. 多层权限检查
- 支持单权限检查：用户必须拥有特定权限
- 支持任意权限检查：用户拥有任意一个权限即可
- 支持全部权限检查：用户必须拥有所有权限

## 配置和部署

### 1. 服务注册

在`AuthServiceProvider`中注册相关服务：

```go
// 注册RBAC权限服务（防腐层）
container.RegisterSingleton("auth.rbac_permission_service", func() interface{} {
    var rbacAppService rbacApp.RBACApplicationService
    if container.IsRegistered("rbac.application_service") {
        rbacAppService = container.Get("rbac.application_service").(rbacApp.RBACApplicationService)
    }
    return NewRBACPermissionAdapter(rbacAppService)
})

// 注册RBAC权限检查器
container.RegisterSingleton("auth.rbac_permission_helper", func() interface{} {
    rbacService := container.Get("auth.rbac_permission_service").(application.RBACPermissionService)
    return interfaces.NewRBACPermissionHelper(rbacService)
})
```

### 2. 路由配置

```go
// 创建路由时传入权限检查器
totpRoutes := NewTOTPRoutes(totpAuthService, authMiddleware, permissionHelper)

// 注册管理员路由
totpRoutes.RegisterAdminRoutes(router)
```

### 3. 权限数据初始化

需要在RBAC系统中预先创建以下权限和角色：

```sql
-- 权限
INSERT INTO permissions (code, name, description) VALUES
('totp:admin', 'TOTP管理员', '完整的TOTP管理权限'),
('totp:security:view', 'TOTP安全查看', '查看TOTP安全信息'),
('totp:security:manage', 'TOTP安全管理', '管理TOTP安全设置'),
('totp:monitor:view', 'TOTP监控查看', '查看TOTP监控信息'),
('totp:monitor:reset', 'TOTP监控重置', '重置TOTP监控数据'),
('system:admin', '系统管理员', '系统级管理权限');

-- 角色
INSERT INTO roles (name, description) VALUES
('totp_admin', 'TOTP管理员角色'),
('security_admin', '安全管理员角色'),
('system_admin', '系统管理员角色');

-- 角色权限关联
INSERT INTO role_permissions (role_id, permission_id) VALUES
-- TOTP管理员拥有所有TOTP权限
-- 安全管理员拥有安全相关权限
-- 系统管理员拥有所有权限
```

## 使用示例

### 1. 在处理器中使用权限检查

```go
func (h *TOTPSecurityHandler) GetSecurityMetrics(c *gin.Context) {
    // 检查安全权限
    if !h.checkSecurityPermission(c) {
        return // 权限检查失败，已返回错误响应
    }
    
    // 执行业务逻辑
    // ...
}
```

### 2. 使用中间件进行权限检查

```go
// 在路由中使用权限中间件
admin.Use(permissionHelper.RequirePermission("totp:admin"))
admin.GET("/metrics", handler.GetMetrics)

// 或者要求任意一个权限
admin.Use(permissionHelper.RequireAnyPermission([]string{
    "totp:security:view", 
    "totp:admin", 
    "system:admin",
}))
```

### 3. 程序化权限检查

```go
// 在业务逻辑中检查权限
hasPermission, err := permissionHelper.CheckPermission(ctx, userID, "totp:security:manage")
if err != nil {
    return fmt.Errorf("权限检查失败: %w", err)
}

if !hasPermission {
    return fmt.Errorf("权限不足")
}
```

## 监控和维护

### 1. 权限检查性能监控
- 监控权限检查的响应时间
- 监控缓存命中率
- 监控权限检查失败率

### 2. 安全审计
- 定期审查权限分配
- 监控异常权限检查模式
- 审计权限变更历史

### 3. 故障处理
- 监控RBAC服务可用性
- 配置降级策略
- 设置告警机制

## 总结

通过实现完整的RBAC权限集成，TOTP安全功能和监控功能现在具备了：

1. **细粒度权限控制**: 不同的操作需要不同的权限
2. **防腐层保护**: Auth上下文与RBAC上下文解耦
3. **安全默认**: 权限检查失败时默认拒绝访问
4. **降级处理**: RBAC不可用时提供基础权限检查
5. **完整审计**: 所有权限操作都有审计记录
6. **易于扩展**: 可以轻松添加新的权限和角色

这个实现确保了TOTP系统的安全性和可维护性，同时保持了良好的架构设计原则。