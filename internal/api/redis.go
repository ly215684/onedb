package api

import (
	"context"

	"github.com/ly215684/onedb/internal/db"
	"github.com/ly215684/onedb/internal/model"
)

// RedisService 提供 Redis 键浏览与编辑。
type RedisService struct {
	manager *db.Manager
}

// Scan 扫描匹配的键。
func (s *RedisService) Scan(ctx context.Context, id string, dbIndex int, pattern string) ([]model.RedisKeyInfo, error) {
	return s.manager.RedisScan(ctx, id, dbIndex, pattern)
}

// Value 读取键值。
func (s *RedisService) Value(ctx context.Context, id string, dbIndex int, key string) (model.RedisValue, error) {
	return s.manager.RedisValue(ctx, id, dbIndex, key)
}

// Set 写入字符串键。
func (s *RedisService) Set(ctx context.Context, id string, dbIndex int, key string, value string, ttl int) error {
	return s.manager.RedisSet(ctx, id, dbIndex, key, value, ttl)
}

// Delete 删除键。
func (s *RedisService) Delete(ctx context.Context, id string, dbIndex int, key string) (int64, error) {
	return s.manager.RedisDelete(ctx, id, dbIndex, key)
}

// Stats 返回键数量与内存占用。
func (s *RedisService) Stats(ctx context.Context, id string, dbIndex int) (model.RedisStats, error) {
	keys, memory, err := s.manager.RedisStats(ctx, id, dbIndex)
	if err != nil {
		return model.RedisStats{}, err
	}
	return model.RedisStats{Keys: keys, Memory: memory}, nil
}