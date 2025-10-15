package events

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"time"

	"moeserver/internal/domain"
)

// EventSerializer 事件序列化器接口
type EventSerializer interface {
	Serialize(event domain.DomainEvent) ([]byte, error)
	Deserialize(data []byte, eventType reflect.Type) (domain.DomainEvent, error)
	GetContentType() string
}

// JSONEventSerializer JSON事件序列化器
type JSONEventSerializer struct{}

// NewJSONEventSerializer 创建JSON事件序列化器
func NewJSONEventSerializer() *JSONEventSerializer {
	return &JSONEventSerializer{}
}

// Serialize 序列化事件
func (s *JSONEventSerializer) Serialize(event domain.DomainEvent) ([]byte, error) {
	if event == nil {
		return nil, fmt.Errorf("event cannot be nil")
	}

	// 创建序列化事件结构
	serializedEvent := SerializedEvent{
		EventID:       event.EventID(),
		EventType:     event.EventType(),
		AggregateID:   event.AggregateID(),
		AggregateType: event.AggregateType(),
		OccurredOn:    event.OccurredOn(),
		Version:       event.EventVersion(),
		Data:          event.EventData(),
	}

	// 如果事件有额外的字段，通过反射获取
	eventValue := reflect.ValueOf(event)
	if eventValue.Kind() == reflect.Ptr {
		eventValue = eventValue.Elem()
	}

	eventType := eventValue.Type()
	additionalData := make(map[string]interface{})

	for i := 0; i < eventValue.NumField(); i++ {
		field := eventType.Field(i)
		fieldValue := eventValue.Field(i)

		// 跳过嵌入的BaseDomainEvent字段
		if field.Anonymous && field.Type.Name() == "BaseDomainEvent" {
			continue
		}

		// 跳过未导出的字段
		if !fieldValue.CanInterface() {
			continue
		}

		// 获取字段的JSON标签名称
		jsonTag := field.Tag.Get("json")
		fieldName := field.Name
		if jsonTag != "" && jsonTag != "-" {
			fieldName = jsonTag
		}

		additionalData[fieldName] = fieldValue.Interface()
	}

	// 合并额外数据到Data字段
	if serializedEvent.Data == nil {
		serializedEvent.Data = make(map[string]interface{})
	}
	for key, value := range additionalData {
		serializedEvent.Data[key] = value
	}

	return json.Marshal(serializedEvent)
}

// Deserialize 反序列化事件
func (s *JSONEventSerializer) Deserialize(data []byte, eventType reflect.Type) (domain.DomainEvent, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("data cannot be empty")
	}
	if eventType == nil {
		return nil, fmt.Errorf("event type cannot be nil")
	}

	// 解析序列化事件
	var serializedEvent SerializedEvent
	if err := json.Unmarshal(data, &serializedEvent); err != nil {
		return nil, fmt.Errorf("failed to unmarshal serialized event: %w", err)
	}

	// 创建事件实例
	if eventType.Kind() == reflect.Ptr {
		eventType = eventType.Elem()
	}

	eventValue := reflect.New(eventType)
	event := eventValue.Interface().(domain.DomainEvent)

	// 如果事件有BaseDomainEvent字段，设置基础数据
	if baseEventField := eventValue.Elem().FieldByName("BaseDomainEvent"); baseEventField.IsValid() && baseEventField.CanSet() {
		baseEvent := domain.NewBaseDomainEventWithData(
			serializedEvent.EventType,
			serializedEvent.AggregateID,
			serializedEvent.AggregateType,
			serializedEvent.Version,
			serializedEvent.Data,
		)
		baseEventField.Set(reflect.ValueOf(baseEvent))
	}

	// 设置其他字段
	s.setEventFields(eventValue.Elem(), serializedEvent.Data)

	return event, nil
}

// GetContentType 获取内容类型
func (s *JSONEventSerializer) GetContentType() string {
	return "application/json"
}

// setEventFields 设置事件字段
func (s *JSONEventSerializer) setEventFields(eventValue reflect.Value, data map[string]interface{}) {
	eventType := eventValue.Type()

	for i := 0; i < eventValue.NumField(); i++ {
		field := eventType.Field(i)
		fieldValue := eventValue.Field(i)

		// 跳过嵌入的BaseDomainEvent字段
		if field.Anonymous && field.Type.Name() == "BaseDomainEvent" {
			continue
		}

		// 跳过不可设置的字段
		if !fieldValue.CanSet() {
			continue
		}

		// 获取字段的JSON标签名称
		jsonTag := field.Tag.Get("json")
		fieldName := field.Name
		if jsonTag != "" && jsonTag != "-" {
			fieldName = jsonTag
		}

		// 从数据中获取值并设置
		if value, exists := data[fieldName]; exists {
			s.setFieldValue(fieldValue, value)
		}
	}
}

// setFieldValue 设置字段值
func (s *JSONEventSerializer) setFieldValue(fieldValue reflect.Value, value interface{}) {
	if value == nil {
		return
	}

	valueReflect := reflect.ValueOf(value)
	fieldType := fieldValue.Type()

	// 类型匹配，直接设置
	if valueReflect.Type().AssignableTo(fieldType) {
		fieldValue.Set(valueReflect)
		return
	}

	// 类型转换
	switch fieldType.Kind() {
	case reflect.String:
		if str, ok := value.(string); ok {
			fieldValue.SetString(str)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if num, ok := value.(float64); ok {
			fieldValue.SetInt(int64(num))
		} else if num, ok := value.(int64); ok {
			fieldValue.SetInt(num)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if num, ok := value.(float64); ok {
			fieldValue.SetUint(uint64(num))
		} else if num, ok := value.(uint64); ok {
			fieldValue.SetUint(num)
		}
	case reflect.Float32, reflect.Float64:
		if num, ok := value.(float64); ok {
			fieldValue.SetFloat(num)
		}
	case reflect.Bool:
		if b, ok := value.(bool); ok {
			fieldValue.SetBool(b)
		}
	case reflect.Slice:
		if slice, ok := value.([]interface{}); ok {
			s.setSliceValue(fieldValue, slice)
		}
	case reflect.Map:
		if m, ok := value.(map[string]interface{}); ok {
			s.setMapValue(fieldValue, m)
		}
	case reflect.Struct:
		if fieldType == reflect.TypeOf(time.Time{}) {
			if timeStr, ok := value.(string); ok {
				if t, err := time.Parse(time.RFC3339, timeStr); err == nil {
					fieldValue.Set(reflect.ValueOf(t))
				}
			}
		}
	}
}

// setSliceValue 设置切片值
func (s *JSONEventSerializer) setSliceValue(fieldValue reflect.Value, slice []interface{}) {
	fieldType := fieldValue.Type()

	newSlice := reflect.MakeSlice(fieldType, len(slice), len(slice))
	for i, item := range slice {
		elemValue := newSlice.Index(i)
		s.setFieldValue(elemValue, item)
	}

	fieldValue.Set(newSlice)
}

// setMapValue 设置映射值
func (s *JSONEventSerializer) setMapValue(fieldValue reflect.Value, m map[string]interface{}) {
	fieldType := fieldValue.Type()
	keyType := fieldType.Key()
	valueType := fieldType.Elem()

	newMap := reflect.MakeMap(fieldType)
	for k, v := range m {
		keyValue := reflect.ValueOf(k)
		if keyValue.Type().AssignableTo(keyType) {
			elemValue := reflect.New(valueType).Elem()
			s.setFieldValue(elemValue, v)
			newMap.SetMapIndex(keyValue, elemValue)
		}
	}

	fieldValue.Set(newMap)
}

// EventRegistry 事件注册表
type EventRegistry struct {
	eventTypes map[string]reflect.Type
	mutex      sync.RWMutex
}

// NewEventRegistry 创建事件注册表
func NewEventRegistry() *EventRegistry {
	return &EventRegistry{
		eventTypes: make(map[string]reflect.Type),
	}
}

// RegisterEventType 注册事件类型
func (r *EventRegistry) RegisterEventType(eventType reflect.Type) error {
	if eventType == nil {
		return fmt.Errorf("event type cannot be nil")
	}

	r.mutex.Lock()
	defer r.mutex.Unlock()

	typeName := eventType.String()
	if _, exists := r.eventTypes[typeName]; exists {
		return fmt.Errorf("event type %s is already registered", typeName)
	}

	r.eventTypes[typeName] = eventType
	return nil
}

// GetEventType 获取事件类型
func (r *EventRegistry) GetEventType(typeName string) (reflect.Type, error) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	eventType, exists := r.eventTypes[typeName]
	if !exists {
		return nil, fmt.Errorf("event type %s is not registered", typeName)
	}

	return eventType, nil
}

// GetRegisteredTypes 获取所有已注册的类型
func (r *EventRegistry) GetRegisteredTypes() []string {
	r.mutex.RLock()
	defer r.mutex.RUnlock()

	types := make([]string, 0, len(r.eventTypes))
	for typeName := range r.eventTypes {
		types = append(types, typeName)
	}

	return types
}

// SerializationManager 序列化管理器
type SerializationManager struct {
	serializers map[string]EventSerializer
	registry    *EventRegistry
	mutex       sync.RWMutex
}

// NewSerializationManager 创建序列化管理器
func NewSerializationManager() *SerializationManager {
	manager := &SerializationManager{
		serializers: make(map[string]EventSerializer),
		registry:    NewEventRegistry(),
	}

	// 注册默认序列化器
	manager.RegisterSerializer("json", NewJSONEventSerializer())

	return manager
}

// RegisterSerializer 注册序列化器
func (m *SerializationManager) RegisterSerializer(name string, serializer EventSerializer) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.serializers[name] = serializer
}

// GetSerializer 获取序列化器
func (m *SerializationManager) GetSerializer(name string) (EventSerializer, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	serializer, exists := m.serializers[name]
	if !exists {
		return nil, fmt.Errorf("serializer %s is not registered", name)
	}

	return serializer, nil
}

// GetEventRegistry 获取事件注册表
func (m *SerializationManager) GetEventRegistry() *EventRegistry {
	return m.registry
}

// SerializeEvent 序列化事件
func (m *SerializationManager) SerializeEvent(event domain.DomainEvent, serializerName string) ([]byte, error) {
	serializer, err := m.GetSerializer(serializerName)
	if err != nil {
		return nil, err
	}

	return serializer.Serialize(event)
}

// DeserializeEvent 反序列化事件
func (m *SerializationManager) DeserializeEvent(data []byte, eventTypeName, serializerName string) (domain.DomainEvent, error) {
	serializer, err := m.GetSerializer(serializerName)
	if err != nil {
		return nil, err
	}

	eventType, err := m.registry.GetEventType(eventTypeName)
	if err != nil {
		return nil, err
	}

	return serializer.Deserialize(data, eventType)
}

// 全局序列化管理器
var (
	globalSerializationManager *SerializationManager
	serializationOnce          sync.Once
)

// GetGlobalSerializationManager 获取全局序列化管理器
func GetGlobalSerializationManager() *SerializationManager {
	serializationOnce.Do(func() {
		globalSerializationManager = NewSerializationManager()
	})
	return globalSerializationManager
}
