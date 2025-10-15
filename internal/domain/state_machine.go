package domain

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// State 状态接口
type State interface {
	Name() string
	IsValid() bool
	CanTransitionTo(target State) bool
}

// BaseState 状态基类
type BaseState struct {
	name        string
	validStates map[string]bool
}

// NewBaseState 创建基础状态
func NewBaseState(name string, validTransitions ...string) *BaseState {
	validStates := make(map[string]bool)
	for _, state := range validTransitions {
		validStates[state] = true
	}

	return &BaseState{
		name:        name,
		validStates: validStates,
	}
}

// Name 返回状态名称
func (s *BaseState) Name() string {
	return s.name
}

// IsValid 检查状态是否有效
func (s *BaseState) IsValid() bool {
	return s.name != ""
}

// CanTransitionTo 检查是否可以转换到目标状态
func (s *BaseState) CanTransitionTo(target State) bool {
	return s.validStates[target.Name()]
}

// Transition 状态转换
type Transition struct {
	From      State
	To        State
	Event     string
	Condition func(context.Context, StateMachine) bool
	Action    func(context.Context, StateMachine) error
}

// NewTransition 创建状态转换
func NewTransition(from, to State, event string) *Transition {
	return &Transition{
		From:  from,
		To:    to,
		Event: event,
	}
}

// WithCondition 添加转换条件
func (t *Transition) WithCondition(condition func(context.Context, StateMachine) bool) *Transition {
	t.Condition = condition
	return t
}

// WithAction 添加转换动作
func (t *Transition) WithAction(action func(context.Context, StateMachine) error) *Transition {
	t.Action = action
	return t
}

// CanExecute 检查转换是否可以执行
func (t *Transition) CanExecute(ctx context.Context, sm StateMachine) bool {
	// 检查当前状态是否匹配
	if sm.CurrentState().Name() != t.From.Name() {
		return false
	}

	// 检查状态转换是否允许
	if !t.From.CanTransitionTo(t.To) {
		return false
	}

	// 检查自定义条件
	if t.Condition != nil {
		return t.Condition(ctx, sm)
	}

	return true
}

// Execute 执行状态转换
func (t *Transition) Execute(ctx context.Context, sm StateMachine) error {
	if !t.CanExecute(ctx, sm) {
		return fmt.Errorf("transition from %s to %s is not allowed", t.From.Name(), t.To.Name())
	}

	// 执行转换动作
	if t.Action != nil {
		if err := t.Action(ctx, sm); err != nil {
			return fmt.Errorf("transition action failed: %w", err)
		}
	}

	// 更新状态
	return sm.SetState(t.To)
}

// StateMachine 状态机接口
type StateMachine interface {
	CurrentState() State
	SetState(state State) error
	TriggerEvent(ctx context.Context, event string) error
	CanTriggerEvent(ctx context.Context, event string) bool
	GetAvailableEvents(ctx context.Context) []string
	GetTransitionHistory() []StateTransitionRecord
	AddTransition(transition *Transition)
	GetTransitions() []*Transition
}

// StateTransitionRecord 状态转换记录
type StateTransitionRecord struct {
	From       string    `json:"from"`
	To         string    `json:"to"`
	Event      string    `json:"event"`
	Timestamp  time.Time `json:"timestamp"`
	Context    string    `json:"context,omitempty"`
	ExecutedBy string    `json:"executed_by,omitempty"`
}

// BaseStateMachine 状态机基类
type BaseStateMachine struct {
	currentState State
	transitions  []*Transition
	history      []StateTransitionRecord
	mutex        sync.RWMutex
}

// NewBaseStateMachine 创建基础状态机
func NewBaseStateMachine(initialState State) *BaseStateMachine {
	return &BaseStateMachine{
		currentState: initialState,
		transitions:  make([]*Transition, 0),
		history:      make([]StateTransitionRecord, 0),
		mutex:        sync.RWMutex{},
	}
}

// CurrentState 返回当前状态
func (sm *BaseStateMachine) CurrentState() State {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()
	return sm.currentState
}

// SetState 设置状态
func (sm *BaseStateMachine) SetState(state State) error {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()

	if !state.IsValid() {
		return fmt.Errorf("invalid state: %s", state.Name())
	}

	oldState := sm.currentState
	sm.currentState = state

	// 记录状态转换历史
	record := StateTransitionRecord{
		From:      oldState.Name(),
		To:        state.Name(),
		Timestamp: time.Now(),
	}
	sm.history = append(sm.history, record)

	return nil
}

// TriggerEvent 触发事件
func (sm *BaseStateMachine) TriggerEvent(ctx context.Context, event string) error {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()

	// 查找匹配的转换
	for _, transition := range sm.transitions {
		if transition.Event == event && transition.CanExecute(ctx, sm) {
			return transition.Execute(ctx, sm)
		}
	}

	return fmt.Errorf("no valid transition found for event '%s' from state '%s'", event, sm.currentState.Name())
}

// CanTriggerEvent 检查是否可以触发事件
func (sm *BaseStateMachine) CanTriggerEvent(ctx context.Context, event string) bool {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()

	for _, transition := range sm.transitions {
		if transition.Event == event && transition.CanExecute(ctx, sm) {
			return true
		}
	}

	return false
}

// GetAvailableEvents 获取可用事件列表
func (sm *BaseStateMachine) GetAvailableEvents(ctx context.Context) []string {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()

	events := make([]string, 0)
	eventSet := make(map[string]bool)

	for _, transition := range sm.transitions {
		if transition.CanExecute(ctx, sm) && !eventSet[transition.Event] {
			events = append(events, transition.Event)
			eventSet[transition.Event] = true
		}
	}

	return events
}

// GetTransitionHistory 获取转换历史
func (sm *BaseStateMachine) GetTransitionHistory() []StateTransitionRecord {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()

	// 返回副本
	history := make([]StateTransitionRecord, len(sm.history))
	copy(history, sm.history)
	return history
}

// AddTransition 添加状态转换
func (sm *BaseStateMachine) AddTransition(transition *Transition) {
	sm.mutex.Lock()
	defer sm.mutex.Unlock()

	sm.transitions = append(sm.transitions, transition)
}

// GetTransitions 获取所有转换
func (sm *BaseStateMachine) GetTransitions() []*Transition {
	sm.mutex.RLock()
	defer sm.mutex.RUnlock()

	// 返回副本
	transitions := make([]*Transition, len(sm.transitions))
	copy(transitions, sm.transitions)
	return transitions
}

// StateMachineBuilder 状态机构建器
type StateMachineBuilder struct {
	states       map[string]State
	transitions  []*Transition
	initialState State
}

// NewStateMachineBuilder 创建状态机构建器
func NewStateMachineBuilder() *StateMachineBuilder {
	return &StateMachineBuilder{
		states:      make(map[string]State),
		transitions: make([]*Transition, 0),
	}
}

// AddState 添加状态
func (b *StateMachineBuilder) AddState(state State) *StateMachineBuilder {
	b.states[state.Name()] = state
	return b
}

// SetInitialState 设置初始状态
func (b *StateMachineBuilder) SetInitialState(state State) *StateMachineBuilder {
	b.initialState = state
	b.AddState(state)
	return b
}

// AddTransition 添加转换
func (b *StateMachineBuilder) AddTransition(from, to, event string) *StateMachineBuilder {
	fromState, fromExists := b.states[from]
	toState, toExists := b.states[to]

	if !fromExists || !toExists {
		panic(fmt.Sprintf("states must be added before creating transitions: from=%s, to=%s", from, to))
	}

	transition := NewTransition(fromState, toState, event)
	b.transitions = append(b.transitions, transition)
	return b
}

// AddTransitionWithCondition 添加带条件的转换
func (b *StateMachineBuilder) AddTransitionWithCondition(from, to, event string,
	condition func(context.Context, StateMachine) bool) *StateMachineBuilder {

	fromState, fromExists := b.states[from]
	toState, toExists := b.states[to]

	if !fromExists || !toExists {
		panic(fmt.Sprintf("states must be added before creating transitions: from=%s, to=%s", from, to))
	}

	transition := NewTransition(fromState, toState, event).WithCondition(condition)
	b.transitions = append(b.transitions, transition)
	return b
}

// AddTransitionWithAction 添加带动作的转换
func (b *StateMachineBuilder) AddTransitionWithAction(from, to, event string,
	action func(context.Context, StateMachine) error) *StateMachineBuilder {

	fromState, fromExists := b.states[from]
	toState, toExists := b.states[to]

	if !fromExists || !toExists {
		panic(fmt.Sprintf("states must be added before creating transitions: from=%s, to=%s", from, to))
	}

	transition := NewTransition(fromState, toState, event).WithAction(action)
	b.transitions = append(b.transitions, transition)
	return b
}

// Build 构建状态机
func (b *StateMachineBuilder) Build() StateMachine {
	if b.initialState == nil {
		panic("initial state must be set")
	}

	sm := NewBaseStateMachine(b.initialState)

	for _, transition := range b.transitions {
		sm.AddTransition(transition)
	}

	return sm
}

// StateMachineFactory 状态机工厂
type StateMachineFactory struct {
	templates map[string]*StateMachineBuilder
}

// NewStateMachineFactory 创建状态机工厂
func NewStateMachineFactory() *StateMachineFactory {
	return &StateMachineFactory{
		templates: make(map[string]*StateMachineBuilder),
	}
}

// RegisterTemplate 注册状态机模板
func (f *StateMachineFactory) RegisterTemplate(name string, builder *StateMachineBuilder) {
	f.templates[name] = builder
}

// CreateStateMachine 创建状态机实例
func (f *StateMachineFactory) CreateStateMachine(templateName string) (StateMachine, error) {
	template, exists := f.templates[templateName]
	if !exists {
		return nil, fmt.Errorf("state machine template '%s' not found", templateName)
	}

	return template.Build(), nil
}
