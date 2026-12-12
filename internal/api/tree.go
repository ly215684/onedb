package api

import (
	"context"

	"github.com/ly215684/onedb/internal/db"
)

// TreeService 提供对象树浏览。
type TreeService struct {
	manager *db.Manager
}

// Databases 返回数据库列表。
func (s *TreeService) Databases(ctx context.Context, id string) ([]string, error) {
	return s.manager.ListDatabases(ctx, id)
}

// Schemas 返回 schema 列表。
func (s *TreeService) Schemas(ctx context.Context, id string, database string) ([]string, error) {
	return s.manager.ListSchemas(ctx, id, database)
}

// Tables 返回表列表。
func (s *TreeService) Tables(ctx context.Context, id string, database string, schema string) ([]string, error) {
	return s.manager.ListTables(ctx, id, database, schema)
}

// Collections 返回集合列表。
func (s *TreeService) Collections(ctx context.Context, id string, database string) ([]string, error) {
	return s.manager.ListCollections(ctx, id, database)
}

// Indexes 返回索引列表。
func (s *TreeService) Indexes(ctx context.Context, id string, database string, collection string) ([]string, error) {
	return s.manager.ListIndexes(ctx, id, database, collection)
}