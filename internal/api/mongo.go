package api

import (
	"context"

	"github.com/ly215684/onedb/internal/db"
	"github.com/ly215684/onedb/internal/model"
)

// MongoService 提供 MongoDB 文档与集合操作。
type MongoService struct {
	manager *db.Manager
}

// Find 分页查询文档。
func (s *MongoService) Find(ctx context.Context, id string, database string, collection string, filter string, page int, pageSize int) (model.MongoDocResult, error) {
	return s.manager.MongoFind(ctx, id, database, collection, filter, page, pageSize)
}

// Count 统计文档数。
func (s *MongoService) Count(ctx context.Context, id string, database string, collection string) (int64, error) {
	return s.manager.MongoCount(ctx, id, database, collection)
}

// Insert 插入文档。
func (s *MongoService) Insert(ctx context.Context, id string, database string, collection string, doc string) (string, error) {
	return s.manager.MongoInsert(ctx, id, database, collection, doc)
}

// UpdateField 更新文档字段。
func (s *MongoService) UpdateField(ctx context.Context, id string, database string, collection string, docID string, field string, valueJSON string) (int64, error) {
	return s.manager.MongoUpdateField(ctx, id, database, collection, docID, field, valueJSON)
}

// Delete 删除文档。
func (s *MongoService) Delete(ctx context.Context, id string, database string, collection string, docID string) (int64, error) {
	return s.manager.MongoDelete(ctx, id, database, collection, docID)
}

// CreateCollection 创建集合。
func (s *MongoService) CreateCollection(ctx context.Context, id string, database string, name string) error {
	return s.manager.CreateCollection(ctx, id, database, name)
}

// DropCollection 删除集合。
func (s *MongoService) DropCollection(ctx context.Context, id string, database string, name string) error {
	return s.manager.DropCollection(ctx, id, database, name)
}

// ClearCollection 清空集合。
func (s *MongoService) ClearCollection(ctx context.Context, id string, database string, name string) error {
	return s.manager.ClearCollection(ctx, id, database, name)
}

// RenameCollection 重命名集合。
func (s *MongoService) RenameCollection(ctx context.Context, id string, database string, oldName string, newName string) error {
	return s.manager.RenameCollection(ctx, id, database, oldName, newName)
}

// DropDatabase 删除数据库。
func (s *MongoService) DropDatabase(ctx context.Context, id string, database string) error {
	return s.manager.DropDatabase(ctx, id, database)
}