package api

import (
	"context"

	"github.com/ly215684/onedb/internal/db"
	"github.com/ly215684/onedb/internal/model"
)

// SQLService 提供 SQL 查询、结构与数据变更。
type SQLService struct {
	manager *db.Manager
}

// Query 执行一条 SQL。
func (s *SQLService) Query(ctx context.Context, id string, req model.QueryRequest) (model.QueryResult, error) {
	return s.manager.Query(ctx, id, req)
}

// Schema 返回表结构。
func (s *SQLService) Schema(ctx context.Context, id string, database string, schema string, table string) (model.TableSchema, error) {
	return s.manager.GetTableSchema(ctx, id, database, schema, table)
}

// ApplySchema 应用结构变更，返回执行的语句。
func (s *SQLService) ApplySchema(ctx context.Context, id string, change model.SchemaChange) ([]string, error) {
	return s.manager.ApplySchemaChange(ctx, id, change)
}

// ApplyData 应用数据变更，返回受影响行数。
func (s *SQLService) ApplyData(ctx context.Context, id string, database string, schema string, table string, changes []model.PendingChange) (int64, error) {
	return s.manager.ApplyDataChanges(ctx, id, database, schema, table, changes)
}

// Er 生成 ER 图。
func (s *SQLService) Er(ctx context.Context, id string, database string, schema string) (model.ERDiagram, error) {
	return s.manager.GetERDiagram(ctx, id, database, schema)
}