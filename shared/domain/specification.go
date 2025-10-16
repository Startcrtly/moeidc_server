package domain

// Specification 规格模式接口
// 用于封装业务规则和查询条件
type Specification[T any] interface {
	// IsSatisfiedBy 检查候选对象是否满足规格
	IsSatisfiedBy(candidate T) bool
}

// AndSpecification 逻辑与规格
type AndSpecification[T any] struct {
	left  Specification[T]
	right Specification[T]
}

// NewAndSpecification 创建逻辑与规格
func NewAndSpecification[T any](left, right Specification[T]) *AndSpecification[T] {
	return &AndSpecification[T]{
		left:  left,
		right: right,
	}
}

// IsSatisfiedBy 实现Specification接口
func (s *AndSpecification[T]) IsSatisfiedBy(candidate T) bool {
	return s.left.IsSatisfiedBy(candidate) && s.right.IsSatisfiedBy(candidate)
}

// OrSpecification 逻辑或规格
type OrSpecification[T any] struct {
	left  Specification[T]
	right Specification[T]
}

// NewOrSpecification 创建逻辑或规格
func NewOrSpecification[T any](left, right Specification[T]) *OrSpecification[T] {
	return &OrSpecification[T]{
		left:  left,
		right: right,
	}
}

// IsSatisfiedBy 实现Specification接口
func (s *OrSpecification[T]) IsSatisfiedBy(candidate T) bool {
	return s.left.IsSatisfiedBy(candidate) || s.right.IsSatisfiedBy(candidate)
}

// NotSpecification 逻辑非规格
type NotSpecification[T any] struct {
	spec Specification[T]
}

// NewNotSpecification 创建逻辑非规格
func NewNotSpecification[T any](spec Specification[T]) *NotSpecification[T] {
	return &NotSpecification[T]{
		spec: spec,
	}
}

// IsSatisfiedBy 实现Specification接口
func (s *NotSpecification[T]) IsSatisfiedBy(candidate T) bool {
	return !s.spec.IsSatisfiedBy(candidate)
}