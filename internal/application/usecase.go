package application

import (
	"context"
	"fmt"
	"time"

	"moeserver/internal/infrastructure/logging"
)

// UseCase 用例接口
type UseCase[TRequest, TResponse any] interface {
	Execute(ctx context.Context, request TRequest) (TResponse, error)
}

// Command 命令接口
type Command interface {
	// 标记接口，用于识别命令
	CommandID() string
	CommandType() string
	Timestamp() time.Time
}

// Query 查询接口
type Query interface {
	// 标记接口，用于识别查询
	QueryID() string
	QueryType() string
	Timestamp() time.Time
}

// CommandHandler 命令处理器接口
type CommandHandler[T Command] interface {
	Handle(ctx context.Context, command T) error
	CanHandle(commandType string) bool
}

// QueryHandler 查询处理器接口
type QueryHandler[TQuery Query, TResult any] interface {
	Handle(ctx context.Context, query TQuery) (TResult, error)
	CanHandle(queryType string) bool
}

// BaseCommand 命令基类
type BaseCommand struct {
	id        string
	cmdType   string
	timestamp time.Time
}

// NewBaseCommand 创建基础命令
func NewBaseCommand(cmdType string) *BaseCommand {
	return &BaseCommand{
		id:        fmt.Sprintf("cmd_%d", time.Now().UnixNano()),
		cmdType:   cmdType,
		timestamp: time.Now(),
	}
}

// CommandID 返回命令ID
func (c *BaseCommand) CommandID() string {
	return c.id
}

// CommandType 返回命令类型
func (c *BaseCommand) CommandType() string {
	return c.cmdType
}

// Timestamp 返回时间戳
func (c *BaseCommand) Timestamp() time.Time {
	return c.timestamp
}

// BaseQuery 查询基类
type BaseQuery struct {
	id        string
	queryType string
	timestamp time.Time
}

// NewBaseQuery 创建基础查询
func NewBaseQuery(queryType string) *BaseQuery {
	return &BaseQuery{
		id:        fmt.Sprintf("qry_%d", time.Now().UnixNano()),
		queryType: queryType,
		timestamp: time.Now(),
	}
}

// QueryID 返回查询ID
func (q *BaseQuery) QueryID() string {
	return q.id
}

// QueryType 返回查询类型
func (q *BaseQuery) QueryType() string {
	return q.queryType
}

// Timestamp 返回时间戳
func (q *BaseQuery) Timestamp() time.Time {
	return q.timestamp
}

// BaseUseCase 用例基类
type BaseUseCase struct {
	logger logging.Logger
}

// NewBaseUseCase 创建新的基础用例
func NewBaseUseCase(logger logging.Logger) *BaseUseCase {
	return &BaseUseCase{
		logger: logger,
	}
}

// LogInfo 记录信息日志
func (uc *BaseUseCase) LogInfo(msg string, fields ...logging.Field) {
	if uc.logger != nil {
		uc.logger.Info(msg, fields...)
	}
}

// LogError 记录错误日志
func (uc *BaseUseCase) LogError(msg string, fields ...logging.Field) {
	if uc.logger != nil {
		uc.logger.Error(msg, fields...)
	}
}

// BaseCommandHandler 命令处理器基类
type BaseCommandHandler[T Command] struct {
	*BaseUseCase
	supportedCommandType string
}

// NewBaseCommandHandler 创建基础命令处理器
func NewBaseCommandHandler[T Command](logger logging.Logger, commandType string) *BaseCommandHandler[T] {
	return &BaseCommandHandler[T]{
		BaseUseCase:          NewBaseUseCase(logger),
		supportedCommandType: commandType,
	}
}

// CanHandle 检查是否可以处理指定类型的命令
func (h *BaseCommandHandler[T]) CanHandle(commandType string) bool {
	return h.supportedCommandType == commandType
}

// Handle 默认处理方法（需要子类重写）
func (h *BaseCommandHandler[T]) Handle(ctx context.Context, command T) error {
	return fmt.Errorf("handle method not implemented for command type %s", h.supportedCommandType)
}

// BaseQueryHandler 查询处理器基类
type BaseQueryHandler[TQuery Query, TResult any] struct {
	*BaseUseCase
	supportedQueryType string
}

// NewBaseQueryHandler 创建基础查询处理器
func NewBaseQueryHandler[TQuery Query, TResult any](logger logging.Logger, queryType string) *BaseQueryHandler[TQuery, TResult] {
	return &BaseQueryHandler[TQuery, TResult]{
		BaseUseCase:        NewBaseUseCase(logger),
		supportedQueryType: queryType,
	}
}

// CanHandle 检查是否可以处理指定类型的查询
func (h *BaseQueryHandler[TQuery, TResult]) CanHandle(queryType string) bool {
	return h.supportedQueryType == queryType
}

// Handle 默认处理方法（需要子类重写）
func (h *BaseQueryHandler[TQuery, TResult]) Handle(ctx context.Context, query TQuery) (TResult, error) {
	var zero TResult
	return zero, fmt.Errorf("handle method not implemented for query type %s", h.supportedQueryType)
}

// CommandBus 命令总线接口
type CommandBus interface {
	Send(ctx context.Context, command Command) error
	RegisterHandler(handler interface{}) error
}

// QueryBus 查询总线接口
type QueryBus interface {
	Send(ctx context.Context, query Query) (interface{}, error)
	RegisterHandler(handler interface{}) error
}

// DefaultCommandBus 默认命令总线实现
type DefaultCommandBus struct {
	handlers map[string]interface{}
	logger   logging.Logger
}

// NewDefaultCommandBus 创建默认命令总线
func NewDefaultCommandBus(logger logging.Logger) *DefaultCommandBus {
	return &DefaultCommandBus{
		handlers: make(map[string]interface{}),
		logger:   logger,
	}
}

// RegisterHandler 注册命令处理器
func (bus *DefaultCommandBus) RegisterHandler(handler interface{}) error {
	// 这里需要使用反射来获取处理器支持的命令类型
	// 为了简化，这里使用类型断言
	if h, ok := handler.(interface{ CanHandle(string) bool }); ok {
		// 这里应该通过反射获取实际的命令类型
		// 为了简化，暂时跳过具体实现
		_ = h
	}

	return nil
}

// Send 发送命令
func (bus *DefaultCommandBus) Send(ctx context.Context, command Command) error {
	commandType := command.CommandType()

	handler, exists := bus.handlers[commandType]
	if !exists {
		return fmt.Errorf("no handler found for command type: %s", commandType)
	}

	// 这里需要类型断言来调用具体的处理器
	// 为了简化，暂时返回未实现错误
	_ = handler
	return fmt.Errorf("command bus send not fully implemented")
}

// DefaultQueryBus 默认查询总线实现
type DefaultQueryBus struct {
	handlers map[string]interface{}
	logger   logging.Logger
}

// NewDefaultQueryBus 创建默认查询总线
func NewDefaultQueryBus(logger logging.Logger) *DefaultQueryBus {
	return &DefaultQueryBus{
		handlers: make(map[string]interface{}),
		logger:   logger,
	}
}

// RegisterHandler 注册查询处理器
func (bus *DefaultQueryBus) RegisterHandler(handler interface{}) error {
	// 类似命令总线的实现
	return nil
}

// Send 发送查询
func (bus *DefaultQueryBus) Send(ctx context.Context, query Query) (interface{}, error) {
	queryType := query.QueryType()

	handler, exists := bus.handlers[queryType]
	if !exists {
		return nil, fmt.Errorf("no handler found for query type: %s", queryType)
	}

	// 这里需要类型断言来调用具体的处理器
	// 为了简化，暂时返回未实现错误
	_ = handler
	return nil, fmt.Errorf("query bus send not fully implemented")
}

// UseCaseExecutor 用例执行器
type UseCaseExecutor struct {
	logger logging.Logger
}

// NewUseCaseExecutor 创建用例执行器
func NewUseCaseExecutor(logger logging.Logger) *UseCaseExecutor {
	return &UseCaseExecutor{
		logger: logger,
	}
}

// Execute 执行用例
func (executor *UseCaseExecutor) Execute(ctx context.Context, useCase interface{}, request interface{}) (interface{}, error) {
	start := time.Now()

	// 记录开始执行
	if executor.logger != nil {
		executor.logger.Info("UseCase execution started",
			logging.NewField("usecase_type", fmt.Sprintf("%T", useCase)),
			logging.NewField("request_type", fmt.Sprintf("%T", request)))
	}

	defer func() {
		duration := time.Since(start)
		if executor.logger != nil {
			executor.logger.Info("UseCase execution completed",
				logging.NewField("duration", duration))
		}
	}()

	// 这里需要使用反射来调用用例的Execute方法
	// 为了简化，暂时返回未实现错误
	return nil, fmt.Errorf("use case executor not fully implemented")
}
