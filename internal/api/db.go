package api

import (
	"context"

	"github.com/ly215684/onedb/internal/db"
	"github.com/ly215684/onedb/internal/model"
)

// DBService 提供库与表的维护操作。
type DBService struct {
	manager *db.Manager
}

// CreateDatabase 创建数据库。
func (s *DBService) CreateDatabase(ctx context.Context, id string, name string) error {
	return s.manager.CreateDatabase(ctx, id, name)
}

// DropDatabase 删除数据库。
func (s *DBService) DropDatabase(ctx context.Context, id string, database string) error {
	return s.manager.DropDatabase(ctx, id, database)
}

// CreateTable 创建数据表。
func (s *DBService) CreateTable(ctx context.Context, id string, database string, schema string, spec model.CreateTableSpec) error {
	return s.manager.CreateTable(ctx, id, database, schema, spec)
}

// DropTable 删除数据表。
func (s *DBService) DropTable(ctx context.Context, id string, database string, schema string, table string) error {
	return s.manager.DropTable(ctx, id, database, schema, table)
}

// TruncateTable 清空数据表。
func (s *DBService) TruncateTable(ctx context.Context, id string, database string, schema string, table string) error {
	return s.manager.TruncateTable(ctx, id, database, schema, table)
}

// RenameTable 重命名数据表。
func (s *DBService) RenameTable(ctx context.Context, id string, database string, schema string, oldName string, newName string) error {
	return s.manager.RenameTable(ctx, id, database, schema, oldName, newName)
}