package persistence

import (
	"fmt"
	"strings"

	"moeserver/internal/domain"
)

// QueryBuilder 查询构建器接口
type QueryBuilder interface {
	Select(columns ...string) QueryBuilder
	From(table string) QueryBuilder
	Where(condition string, args ...interface{}) QueryBuilder
	WhereIn(column string, values []interface{}) QueryBuilder
	WhereNotIn(column string, values []interface{}) QueryBuilder
	WhereBetween(column string, start, end interface{}) QueryBuilder
	WhereNull(column string) QueryBuilder
	WhereNotNull(column string) QueryBuilder
	WhereLike(column, pattern string) QueryBuilder
	Join(table, condition string) QueryBuilder
	LeftJoin(table, condition string) QueryBuilder
	RightJoin(table, condition string) QueryBuilder
	InnerJoin(table, condition string) QueryBuilder
	GroupBy(columns ...string) QueryBuilder
	Having(condition string, args ...interface{}) QueryBuilder
	OrderBy(column string, direction ...string) QueryBuilder
	Limit(limit int) QueryBuilder
	Offset(offset int) QueryBuilder
	Build() (string, []interface{})
	Count() QueryBuilder
	Distinct() QueryBuilder
}

// SQLQueryBuilder SQL查询构建器实现
type SQLQueryBuilder struct {
	selectColumns []string
	fromTable     string
	whereClause   []string
	whereArgs     []interface{}
	joinClause    []string
	groupByClause []string
	havingClause  []string
	havingArgs    []interface{}
	orderByClause []string
	limitValue    int
	offsetValue   int
	isCount       bool
	isDistinct    bool
}

// NewSQLQueryBuilder 创建SQL查询构建器
func NewSQLQueryBuilder() QueryBuilder {
	return &SQLQueryBuilder{
		selectColumns: make([]string, 0),
		whereClause:   make([]string, 0),
		whereArgs:     make([]interface{}, 0),
		joinClause:    make([]string, 0),
		groupByClause: make([]string, 0),
		havingClause:  make([]string, 0),
		havingArgs:    make([]interface{}, 0),
		orderByClause: make([]string, 0),
		limitValue:    -1,
		offsetValue:   -1,
	}
}

// Select 设置选择列
func (qb *SQLQueryBuilder) Select(columns ...string) QueryBuilder {
	qb.selectColumns = append(qb.selectColumns, columns...)
	return qb
}

// From 设置表名
func (qb *SQLQueryBuilder) From(table string) QueryBuilder {
	qb.fromTable = table
	return qb
}

// Where 添加WHERE条件
func (qb *SQLQueryBuilder) Where(condition string, args ...interface{}) QueryBuilder {
	qb.whereClause = append(qb.whereClause, condition)
	qb.whereArgs = append(qb.whereArgs, args...)
	return qb
}

// WhereIn 添加IN条件
func (qb *SQLQueryBuilder) WhereIn(column string, values []interface{}) QueryBuilder {
	if len(values) == 0 {
		return qb
	}

	placeholders := make([]string, len(values))
	for i := range values {
		placeholders[i] = "?"
	}

	condition := fmt.Sprintf("%s IN (%s)", column, strings.Join(placeholders, ", "))
	qb.whereClause = append(qb.whereClause, condition)
	qb.whereArgs = append(qb.whereArgs, values...)
	return qb
}

// WhereNotIn 添加NOT IN条件
func (qb *SQLQueryBuilder) WhereNotIn(column string, values []interface{}) QueryBuilder {
	if len(values) == 0 {
		return qb
	}

	placeholders := make([]string, len(values))
	for i := range values {
		placeholders[i] = "?"
	}

	condition := fmt.Sprintf("%s NOT IN (%s)", column, strings.Join(placeholders, ", "))
	qb.whereClause = append(qb.whereClause, condition)
	qb.whereArgs = append(qb.whereArgs, values...)
	return qb
}

// WhereBetween 添加BETWEEN条件
func (qb *SQLQueryBuilder) WhereBetween(column string, start, end interface{}) QueryBuilder {
	condition := fmt.Sprintf("%s BETWEEN ? AND ?", column)
	qb.whereClause = append(qb.whereClause, condition)
	qb.whereArgs = append(qb.whereArgs, start, end)
	return qb
}

// WhereNull 添加IS NULL条件
func (qb *SQLQueryBuilder) WhereNull(column string) QueryBuilder {
	condition := fmt.Sprintf("%s IS NULL", column)
	qb.whereClause = append(qb.whereClause, condition)
	return qb
}

// WhereNotNull 添加IS NOT NULL条件
func (qb *SQLQueryBuilder) WhereNotNull(column string) QueryBuilder {
	condition := fmt.Sprintf("%s IS NOT NULL", column)
	qb.whereClause = append(qb.whereClause, condition)
	return qb
}

// WhereLike 添加LIKE条件
func (qb *SQLQueryBuilder) WhereLike(column, pattern string) QueryBuilder {
	condition := fmt.Sprintf("%s LIKE ?", column)
	qb.whereClause = append(qb.whereClause, condition)
	qb.whereArgs = append(qb.whereArgs, pattern)
	return qb
}

// Join 添加JOIN
func (qb *SQLQueryBuilder) Join(table, condition string) QueryBuilder {
	qb.joinClause = append(qb.joinClause, fmt.Sprintf("JOIN %s ON %s", table, condition))
	return qb
}

// LeftJoin 添加LEFT JOIN
func (qb *SQLQueryBuilder) LeftJoin(table, condition string) QueryBuilder {
	qb.joinClause = append(qb.joinClause, fmt.Sprintf("LEFT JOIN %s ON %s", table, condition))
	return qb
}

// RightJoin 添加RIGHT JOIN
func (qb *SQLQueryBuilder) RightJoin(table, condition string) QueryBuilder {
	qb.joinClause = append(qb.joinClause, fmt.Sprintf("RIGHT JOIN %s ON %s", table, condition))
	return qb
}

// InnerJoin 添加INNER JOIN
func (qb *SQLQueryBuilder) InnerJoin(table, condition string) QueryBuilder {
	qb.joinClause = append(qb.joinClause, fmt.Sprintf("INNER JOIN %s ON %s", table, condition))
	return qb
}

// GroupBy 添加GROUP BY
func (qb *SQLQueryBuilder) GroupBy(columns ...string) QueryBuilder {
	qb.groupByClause = append(qb.groupByClause, columns...)
	return qb
}

// Having 添加HAVING条件
func (qb *SQLQueryBuilder) Having(condition string, args ...interface{}) QueryBuilder {
	qb.havingClause = append(qb.havingClause, condition)
	qb.havingArgs = append(qb.havingArgs, args...)
	return qb
}

// OrderBy 添加ORDER BY
func (qb *SQLQueryBuilder) OrderBy(column string, direction ...string) QueryBuilder {
	dir := "ASC"
	if len(direction) > 0 && strings.ToUpper(direction[0]) == "DESC" {
		dir = "DESC"
	}
	qb.orderByClause = append(qb.orderByClause, fmt.Sprintf("%s %s", column, dir))
	return qb
}

// Limit 设置LIMIT
func (qb *SQLQueryBuilder) Limit(limit int) QueryBuilder {
	qb.limitValue = limit
	return qb
}

// Offset 设置OFFSET
func (qb *SQLQueryBuilder) Offset(offset int) QueryBuilder {
	qb.offsetValue = offset
	return qb
}

// Count 设置为计数查询
func (qb *SQLQueryBuilder) Count() QueryBuilder {
	qb.isCount = true
	return qb
}

// Distinct 设置DISTINCT
func (qb *SQLQueryBuilder) Distinct() QueryBuilder {
	qb.isDistinct = true
	return qb
}

// Build 构建SQL查询
func (qb *SQLQueryBuilder) Build() (string, []interface{}) {
	var query strings.Builder
	var args []interface{}

	// SELECT子句
	query.WriteString("SELECT ")
	if qb.isDistinct {
		query.WriteString("DISTINCT ")
	}

	if qb.isCount {
		query.WriteString("COUNT(*)")
	} else if len(qb.selectColumns) > 0 {
		query.WriteString(strings.Join(qb.selectColumns, ", "))
	} else {
		query.WriteString("*")
	}

	// FROM子句
	if qb.fromTable != "" {
		query.WriteString(" FROM ")
		query.WriteString(qb.fromTable)
	}

	// JOIN子句
	if len(qb.joinClause) > 0 {
		query.WriteString(" ")
		query.WriteString(strings.Join(qb.joinClause, " "))
	}

	// WHERE子句
	if len(qb.whereClause) > 0 {
		query.WriteString(" WHERE ")
		query.WriteString(strings.Join(qb.whereClause, " AND "))
		args = append(args, qb.whereArgs...)
	}

	// GROUP BY子句
	if len(qb.groupByClause) > 0 {
		query.WriteString(" GROUP BY ")
		query.WriteString(strings.Join(qb.groupByClause, ", "))
	}

	// HAVING子句
	if len(qb.havingClause) > 0 {
		query.WriteString(" HAVING ")
		query.WriteString(strings.Join(qb.havingClause, " AND "))
		args = append(args, qb.havingArgs...)
	}

	// ORDER BY子句
	if len(qb.orderByClause) > 0 && !qb.isCount {
		query.WriteString(" ORDER BY ")
		query.WriteString(strings.Join(qb.orderByClause, ", "))
	}

	// LIMIT子句
	if qb.limitValue > 0 && !qb.isCount {
		query.WriteString(fmt.Sprintf(" LIMIT %d", qb.limitValue))
	}

	// OFFSET子句
	if qb.offsetValue > 0 && !qb.isCount {
		query.WriteString(fmt.Sprintf(" OFFSET %d", qb.offsetValue))
	}

	return query.String(), args
}

// SpecificationQueryBuilder 规约查询构建器
type SpecificationQueryBuilder[T domain.AggregateRoot] struct {
	specifications []domain.Specification[T]
	operator       string // "AND" 或 "OR"
}

// NewSpecificationQueryBuilder 创建规约查询构建器
func NewSpecificationQueryBuilder[T domain.AggregateRoot]() *SpecificationQueryBuilder[T] {
	return &SpecificationQueryBuilder[T]{
		specifications: make([]domain.Specification[T], 0),
		operator:       "AND",
	}
}

// And 添加AND规约
func (sqb *SpecificationQueryBuilder[T]) And(spec domain.Specification[T]) *SpecificationQueryBuilder[T] {
	sqb.specifications = append(sqb.specifications, spec)
	sqb.operator = "AND"
	return sqb
}

// Or 添加OR规约
func (sqb *SpecificationQueryBuilder[T]) Or(spec domain.Specification[T]) *SpecificationQueryBuilder[T] {
	sqb.specifications = append(sqb.specifications, spec)
	sqb.operator = "OR"
	return sqb
}

// Build 构建复合规约
func (sqb *SpecificationQueryBuilder[T]) Build() domain.Specification[T] {
	if len(sqb.specifications) == 0 {
		return nil
	}
	if len(sqb.specifications) == 1 {
		return sqb.specifications[0]
	}
	// 这里需要实现复合规约，暂时返回第一个
	return sqb.specifications[0]
}
