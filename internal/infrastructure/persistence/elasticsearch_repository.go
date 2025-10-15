package persistence

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"moeserver/internal/domain"
)

// ElasticsearchClient Elasticsearch客户端接口
type ElasticsearchClient interface {
	Index(ctx context.Context, index, id string, body interface{}) error
	Get(ctx context.Context, index, id string) (map[string]interface{}, error)
	Update(ctx context.Context, index, id string, body interface{}) error
	Delete(ctx context.Context, index, id string) error
	Search(ctx context.Context, index string, query map[string]interface{}) (*SearchResponse, error)
	CreateIndex(ctx context.Context, index string, mapping map[string]interface{}) error
	IndexExists(ctx context.Context, index string) (bool, error)
	Close() error
}

// SearchResponse 搜索响应
type SearchResponse struct {
	Hits struct {
		Total struct {
			Value int64 `json:"value"`
		} `json:"total"`
		Hits []struct {
			ID     string                 `json:"_id"`
			Source map[string]interface{} `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

// ElasticsearchRepository Elasticsearch仓储实现
type ElasticsearchRepository[T domain.AggregateRoot] struct {
	*BaseRepository[T]
	client    ElasticsearchClient
	indexName string
}

// NewElasticsearchRepository 创建Elasticsearch仓储
func NewElasticsearchRepository[T domain.AggregateRoot](client ElasticsearchClient, uow UnitOfWork, indexName string) *ElasticsearchRepository[T] {
	return &ElasticsearchRepository[T]{
		BaseRepository: NewBaseRepository[T](uow),
		client:         client,
		indexName:      indexName,
	}
}

// Save 保存到Elasticsearch
func (r *ElasticsearchRepository[T]) Save(ctx context.Context, aggregate T) error {
	if err := r.BaseRepository.Save(ctx, aggregate); err != nil {
		return err
	}

	doc, err := r.toDocument(aggregate)
	if err != nil {
		return fmt.Errorf("failed to convert aggregate to document: %w", err)
	}

	if err := r.client.Index(ctx, r.indexName, aggregate.ID(), doc); err != nil {
		return fmt.Errorf("failed to index document: %w", err)
	}

	return nil
}

// FindByID 从Elasticsearch查找
func (r *ElasticsearchRepository[T]) FindByID(ctx context.Context, id string) (T, error) {
	var zero T
	if id == "" {
		return zero, fmt.Errorf("id cannot be empty")
	}

	doc, err := r.client.Get(ctx, r.indexName, id)
	if err != nil {
		return zero, fmt.Errorf("entity with id '%s' not found: %w", id, err)
	}

	return r.fromDocument(doc)
}

// SearchByText 全文搜索
func (r *ElasticsearchRepository[T]) SearchByText(ctx context.Context, text string, fields []string) ([]T, error) {
	query := map[string]interface{}{
		"query": map[string]interface{}{
			"multi_match": map[string]interface{}{
				"query":  text,
				"fields": fields,
			},
		},
		"size": 100,
	}

	response, err := r.client.Search(ctx, r.indexName, query)
	if err != nil {
		return nil, fmt.Errorf("failed to search by text: %w", err)
	}

	return r.fromSearchResponse(response)
}

// toDocument 将聚合根转换为文档
func (r *ElasticsearchRepository[T]) toDocument(aggregate T) (map[string]interface{}, error) {
	data, err := json.Marshal(aggregate)
	if err != nil {
		return nil, err
	}

	var doc map[string]interface{}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}

	return doc, nil
}

// fromDocument 从文档转换为聚合根
func (r *ElasticsearchRepository[T]) fromDocument(doc map[string]interface{}) (T, error) {
	var zero T

	data, err := json.Marshal(doc)
	if err != nil {
		return zero, err
	}

	entityType := reflect.TypeOf(zero).Elem()
	entityValue := reflect.New(entityType)
	entity := entityValue.Interface().(T)

	if err := json.Unmarshal(data, entity); err != nil {
		return zero, err
	}

	return entity, nil
}

// fromSearchResponse 从搜索响应转换为实体列表
func (r *ElasticsearchRepository[T]) fromSearchResponse(response *SearchResponse) ([]T, error) {
	var results []T

	for _, hit := range response.Hits.Hits {
		entity, err := r.fromDocument(hit.Source)
		if err != nil {
			continue
		}
		results = append(results, entity)
	}

	return results, nil
}
