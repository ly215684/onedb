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

// Explain 返回执行计划。
func (s *SQLService) Explain(ctx context.Context, id string, database string, schema string, sql string) (model.QueryResult, error) {
	return s.manager.Explain(ctx, id, database, schema, sql)
}

// Catalog 返回表与列元数据。
func (s *SQLService) Catalog(ctx context.Context, id string, database string, schema string) (model.Catalog, error) {
	return s.manager.Catalog(ctx, id, database, schema)
}

// ObjectDDL 返回对象定义。
func (s *SQLService) ObjectDDL(ctx context.Context, id string, database string, schema string, kind string, name string) (string, error) {
	return s.manager.GetObjectDDL(ctx, id, database, schema, model.ObjectKind(kind), name)
}

// DropObject 删除一个数据库对象。
func (s *SQLService) DropObject(ctx context.Context, id string, database string, schema string, kind string, name string) error {
	return s.manager.DropObject(ctx, id, database, schema, model.ObjectKind(kind), name)
}

// ExecDDL 依次执行 DDL 语句。
func (s *SQLService) ExecDDL(ctx context.Context, id string, database string, schema string, statements []string) error {
	return s.manager.ExecDDL(ctx, id, database, schema, statements)
}

// PreviewData 生成数据变更语句但不执行。
func (s *SQLService) PreviewData(ctx context.Context, id string, database string, schema string, table string, changes []model.PendingChange) ([]string, error) {
	return s.manager.PreviewDataDML(ctx, id, database, schema, table, changes)
}

// DiffSchema 对比两张表结构。
func (s *SQLService) DiffSchema(ctx context.Context, id string, database string, schema string, fromTable string, toTable string) ([]string, error) {
	return s.manager.DiffTableSchema(ctx, id, database, schema, fromTable, toTable)
}