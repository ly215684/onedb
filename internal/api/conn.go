package api

import (
	"context"

	"github.com/ly215684/onedb/internal/db"
	"github.com/ly215684/onedb/internal/model"
	"github.com/ly215684/onedb/internal/store"
)

// ConnService 负责连接配置的持久化与连接生命周期。
type ConnService struct {
	manager *db.Manager
	store   *store.Store
}

// List 返回已保存的连接列表。
func (s *ConnService) List(ctx context.Context) ([]model.ConnectionConfig, error) {
	return s.store.LoadConnections()
}

// Save 覆盖保存连接列表。
func (s *ConnService) Save(ctx context.Context, list []model.ConnectionConfig) (bool, error) {
	if err := s.store.SaveConnections(list); err != nil {
		return false, err
	}
	return true, nil
}

// Test 测试连接配置。
func (s *ConnService) Test(ctx context.Context, config model.ConnectionConfig) (model.TestResult, error) {
	return s.manager.Test(ctx, config), nil
}

// Connect 建立连接。
func (s *ConnService) Connect(ctx context.Context, config model.ConnectionConfig) (model.ConnectResult, error) {
	return s.manager.Connect(ctx, config)
}

// Disconnect 断开连接。
func (s *ConnService) Disconnect(ctx context.Context, id string) (bool, error) {
	s.manager.Disconnect(id)
	return true, nil
}

// IsConnected 判断连接是否在线。
func (s *ConnService) IsConnected(ctx context.Context, id string) (bool, error) {
	return s.manager.IsConnected(id), nil
}