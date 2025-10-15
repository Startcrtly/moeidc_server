package domain

import (
	"context"
	"fmt"
	"strings"
)

// Repository 仓储基接口
type Repository[T AggregateRoot] interface {
	Save(ctx context.Context, aggregate T) error
	FindByID(ctx context.Context, id string) (T, error)
	FindByIDs(ctx context.Context, ids []string) ([]T, error)
	FindAll(ctx context.Context) ([]T, error)
	FindBySpecification(ctx context.Context, spec Specification[T]) ([]T, error)
	FindOneBySpecification(ctx context.Context, spec Specification[T]) (T, error)
	Count(ctx context.Context) (int64, error)
	CountBySpecification(ctx context.Context, spec Specification[T]) (int64, error)
	Exists(ctx context.Context, id string) (bool, error)
	Delete(ctx context.Context, id string) error
	DeleteBySpecification(ctx context.Context, spec Specification[T]) error
}

// ReadOnlyRepository 只读仓储接口
type ReadOnlyRepository[T AggregateRoot] interface {
	FindByID(ctx context.Context, id string) (T, error)
	FindByIDs(ctx context.Context, ids []string) ([]T, error)
	FindAll(ctx context.Context) ([]T, error)
	FindBySpecification(ctx context.Context, spec Specification[T]) ([]T, error)
	FindOneBySpecification(ctx context.Context, spec Specification[T]) (T, error)
	Count(ctx context.Context) (int64, error)
	CountBySpecification(ctx context.Context, spec Specification[T]) (int64, error)
	Exists(ctx context.Context, id string) (bool, error)
}

// WriteOnlyRepository 只写仓储接口
type WriteOnlyRepository[T AggregateRoot] interface {
	Save(ctx context.Context, aggregate T) error
	Delete(ctx context.Context, id string) error
	DeleteBySpecification(ctx context.Context, spec Specification[T]) error
}

// Specification 规格模式接口
type Specification[T any] interface {
	IsSatisfiedBy(candidate T) bool
	And(other Specification[T]) Specification[T]
	Or(other Specification[T]) Specification[T]
	Not() Specification[T]
	ToSQLWhere() (string, []any) // 用于数据库查询
}

// BaseSpecification 规格模式基类
type BaseSpecification[T any] struct {
	predicate func(T) bool
	sqlWhere  string
	sqlArgs   []any
}

// NewSpecification 创建新的规格
func NewSpecification[T any](predicate func(T) bool) Specification[T] {
	return &BaseSpecification[T]{predicate: predicate}
}

// NewSQLSpecification 创建带SQL的规格
func NewSQLSpecification[T any](predicate func(T) bool, sqlWhere string, args ...any) Specification[T] {
	return &BaseSpecification[T]{
		predicate: predicate,
		sqlWhere:  sqlWhere,
		sqlArgs:   args,
	}
}

// IsSatisfiedBy 检查候选对象是否满足规格
func (s *BaseSpecification[T]) IsSatisfiedBy(candidate T) bool {
	return s.predicate(candidate)
}

// And 与操作
func (s *BaseSpecification[T]) And(other Specification[T]) Specification[T] {
	otherSQL, otherArgs := other.ToSQLWhere()
	var newSQL string
	var newArgs []any

	if s.sqlWhere != "" && otherSQL != "" {
		newSQL = fmt.Sprintf("(%s) AND (%s)", s.sqlWhere, otherSQL)
		newArgs = append(s.sqlArgs, otherArgs...)
	}

	return &BaseSpecification[T]{
		predicate: func(candidate T) bool {
			return s.IsSatisfiedBy(candidate) && other.IsSatisfiedBy(candidate)
		},
		sqlWhere: newSQL,
		sqlArgs:  newArgs,
	}
}

// Or 或操作
func (s *BaseSpecification[T]) Or(other Specification[T]) Specification[T] {
	otherSQL, otherArgs := other.ToSQLWhere()
	var newSQL string
	var newArgs []any

	if s.sqlWhere != "" && otherSQL != "" {
		newSQL = fmt.Sprintf("(%s) OR (%s)", s.sqlWhere, otherSQL)
		newArgs = append(s.sqlArgs, otherArgs...)
	}

	return &BaseSpecification[T]{
		predicate: func(candidate T) bool {
			return s.IsSatisfiedBy(candidate) || other.IsSatisfiedBy(candidate)
		},
		sqlWhere: newSQL,
		sqlArgs:  newArgs,
	}
}

// Not 非操作
func (s *BaseSpecification[T]) Not() Specification[T] {
	var newSQL string
	if s.sqlWhere != "" {
		newSQL = fmt.Sprintf("NOT (%s)", s.sqlWhere)
	}

	return &BaseSpecification[T]{
		predicate: func(candidate T) bool {
			return !s.IsSatisfiedBy(candidate)
		},
		sqlWhere: newSQL,
		sqlArgs:  s.sqlArgs,
	}
}

// ToSQLWhere 转换为SQL WHERE子句
func (s *BaseSpecification[T]) ToSQLWhere() (string, []any) {
	return s.sqlWhere, s.sqlArgs
}

// CompositeSpecification 复合规格
type CompositeSpecification[T any] struct {
	specifications []Specification[T]
	operator       string // "AND" 或 "OR"
}

// NewCompositeSpecification 创建复合规格
func NewCompositeSpecification[T any](operator string, specs ...Specification[T]) Specification[T] {
	return &CompositeSpecification[T]{
		specifications: specs,
		operator:       operator,
	}
}

// IsSatisfiedBy 检查候选对象是否满足复合规格
func (c *CompositeSpecification[T]) IsSatisfiedBy(candidate T) bool {
	if len(c.specifications) == 0 {
		return true
	}

	if c.operator == "AND" {
		for _, spec := range c.specifications {
			if !spec.IsSatisfiedBy(candidate) {
				return false
			}
		}
		return true
	} else if c.operator == "OR" {
		for _, spec := range c.specifications {
			if spec.IsSatisfiedBy(candidate) {
				return true
			}
		}
		return false
	}

	return false
}

// And 与操作
func (c *CompositeSpecification[T]) And(other Specification[T]) Specification[T] {
	newSpecs := append(c.specifications, other)
	return NewCompositeSpecification("AND", newSpecs...)
}

// Or 或操作
func (c *CompositeSpecification[T]) Or(other Specification[T]) Specification[T] {
	newSpecs := append(c.specifications, other)
	return NewCompositeSpecification("OR", newSpecs...)
}

// Not 非操作
func (c *CompositeSpecification[T]) Not() Specification[T] {
	return NewSpecification(func(candidate T) bool {
		return !c.IsSatisfiedBy(candidate)
	})
}

// ToSQLWhere 转换为SQL WHERE子句
func (c *CompositeSpecification[T]) ToSQLWhere() (string, []any) {
	if len(c.specifications) == 0 {
		return "", nil
	}

	var clauses []string
	var args []any

	for _, spec := range c.specifications {
		clause, specArgs := spec.ToSQLWhere()
		if clause != "" {
			clauses = append(clauses, fmt.Sprintf("(%s)", clause))
			args = append(args, specArgs...)
		}
	}

	if len(clauses) == 0 {
		return "", nil
	}

	operator := " AND "
	if c.operator == "OR" {
		operator = " OR "
	}

	return fmt.Sprintf("(%s)", strings.Join(clauses, operator)), args
}
