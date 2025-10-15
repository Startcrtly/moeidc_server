# User Context - Interface Layer

用户上下文的接口层，负责处理HTTP请求和响应，实现用户管理的REST API。

## 组件结构

### 核心组件

- **UserHandler**: 用户HTTP处理器，实现所有用户管理相关的API端点
- **BaseHandler**: 基础处理器，提供通用的请求绑定、验证和错误处理功能
- **ResponseFormatter**: 响应格式化器，统一API响应格式
- **RequestValidator**: 请求验证器，基于struct tags进行参数验证
- **UserRoutes**: 用户路由配置，定义所有用户相关的路由规则

### 支持组件

- **Middleware**: 提供请求ID、日志记录、CORS和恢复中间件
- **ServiceProvider**: 服务提供者，用于依赖注入和组件初始化

## API端点

### 用户管理

| 方法 | 路径 | 描述 |
|------|------|------|
| POST | `/users` | 创建用户 |
| GET | `/users` | 获取用户列表（分页） |
| GET | `/users/{id}` | 获取用户信息 |
| PUT | `/users/{id}` | 更新用户信息 |
| DELETE | `/users/{id}` | 删除用户 |

### 用户查询

| 方法 | 路径 | 描述 |
|------|------|------|
| GET | `/users/username/{username}` | 根据用户名获取用户 |

### 密码管理

| 方法 | 路径 | 描述 |
|------|------|------|
| PUT | `/users/{id}/password` | 修改用户密码 |

### 用户状态管理

| 方法 | 路径 | 描述 |
|------|------|------|
| POST | `/users/{id}/activate` | 激活用户 |
| POST | `/users/{id}/deactivate` | 停用用户 |

### 内部接口

| 方法 | 路径 | 描述 |
|------|------|------|
| POST | `/users/{id}/login` | 记录用户登录 |

## 使用示例

```go
package main

import (
    "moeserver/contexts/user/interfaces"
    "moeserver/contexts/user/application"
    "moeserver/shared/infrastructure"
    
    "github.com/gin-gonic/gin"
)

func main() {
    // 初始化依赖
    logger := infrastructure.NewLogger()
    userService := application.NewUserService(...)
    
    // 创建服务提供者
    userProvider := interfaces.NewUserInterfaceServiceProvider(logger, userService)
    
    // 创建路由器
    router := gin.New()
    api := router.Group("/api/v1")
    
    // 注册路由
    userProvider.RegisterRoutes(api)
    
    // 启动服务器
    router.Run(":8080")
}
```

## 错误处理

接口层实现了统一的错误处理机制：

- **领域错误**: 自动映射到相应的HTTP状态码
- **验证错误**: 返回400 Bad Request
- **未找到错误**: 返回404 Not Found
- **业务规则错误**: 返回400 Bad Request
- **基础设施错误**: 返回500 Internal Server Error

## 响应格式

所有API响应都遵循统一的格式：

```json
{
  "success": true,
  "data": {...},
  "message": "操作成功",
  "error": null,
  "request_id": "uuid",
  "timestamp": "2023-01-01T00:00:00Z"
}
```

## 分页支持

列表接口支持分页查询：

- `page`: 页码（默认1）
- `page_size`: 每页数量（默认10，最大100）

分页信息通过HTTP头返回：

- `X-Total-Count`: 总记录数
- `X-Page`: 当前页码
- `X-Page-Size`: 每页数量
- `X-Total-Pages`: 总页数

## 中间件

提供以下中间件：

- **RequestIDMiddleware**: 为每个请求生成唯一ID
- **LoggingMiddleware**: 记录请求日志
- **CORSMiddleware**: 处理跨域请求
- **RecoveryMiddleware**: 捕获panic并返回友好错误

## 验证规则

支持以下验证标签：

- `required`: 必填字段
- `email`: 邮箱格式
- `min/max`: 字符串长度限制
- `gte/lte`: 数值范围限制
- `oneof`: 枚举值验证

## 注意事项

1. 所有处理器方法都包含完整的Swagger注释
2. 错误处理遵循领域驱动设计原则
3. 支持请求ID追踪，便于调试和监控
4. 响应格式统一，便于前端处理
5. 支持CORS，便于前后端分离开发