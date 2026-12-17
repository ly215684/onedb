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

// Command 执行原始 Redis 命令。
func (s *RedisService) Command(ctx context.Context, id string, dbIndex int, command string) (model.RedisCommandResult, error) {
	return s.manager.RedisCommand(ctx, id, dbIndex, command)
}

// Rename 重命名键。
func (s *RedisService) Rename(ctx context.Context, id string, dbIndex int, key string, newKey string) error {
	return s.manager.RedisRename(ctx, id, dbIndex, key, newKey)
}

// Expire 设置键 TTL，0 表示永久。
func (s *RedisService) Expire(ctx context.Context, id string, dbIndex int, key string, ttl int) error {
	return s.manager.RedisExpire(ctx, id, dbIndex, key, ttl)
}

// HashSet 写入 hash 字段。
func (s *RedisService) HashSet(ctx context.Context, id string, dbIndex int, key string, field string, value string) error {
	return s.manager.RedisHashSet(ctx, id, dbIndex, key, field, value)
}

// HashDelete 删除 hash 字段。
func (s *RedisService) HashDelete(ctx context.Context, id string, dbIndex int, key string, field string) error {
	return s.manager.RedisHashDelete(ctx, id, dbIndex, key, field)
}

// ListPush 追加 list 元素。
func (s *RedisService) ListPush(ctx context.Context, id string, dbIndex int, key string, value string) error {
	return s.manager.RedisListPush(ctx, id, dbIndex, key, value)
}

// ListSet 按索引修改 list 元素。
func (s *RedisService) ListSet(ctx context.Context, id string, dbIndex int, key string, index int, value string) error {
	return s.manager.RedisListSet(ctx, id, dbIndex, key, index, value)
}

// ListRemove 删除指定索引的 list 元素。
func (s *RedisService) ListRemove(ctx context.Context, id string, dbIndex int, key string, index int) error {
	return s.manager.RedisListRemove(ctx, id, dbIndex, key, index)
}

// SetAdd 添加 set 成员。
func (s *RedisService) SetAdd(ctx context.Context, id string, dbIndex int, key string, member string) error {
	return s.manager.RedisSetAdd(ctx, id, dbIndex, key, member)
}

// SetRemove 删除 set 成员。
func (s *RedisService) SetRemove(ctx context.Context, id string, dbIndex int, key string, member string) error {
	return s.manager.RedisSetRemove(ctx, id, dbIndex, key, member)
}

// ZAdd 添加 zset 成员。
func (s *RedisService) ZAdd(ctx context.Context, id string, dbIndex int, key string, member string, score float64) error {
	return s.manager.RedisZAdd(ctx, id, dbIndex, key, member, score)
}

// ZRemove 删除 zset 成员。
func (s *RedisService) ZRemove(ctx context.Context, id string, dbIndex int, key string, member string) error {
	return s.manager.RedisZRemove(ctx, id, dbIndex, key, member)
}

// DeletePattern 删除匹配的键。
func (s *RedisService) DeletePattern(ctx context.Context, id string, dbIndex int, pattern string) (int64, error) {
	return s.manager.RedisDeletePattern(ctx, id, dbIndex, pattern)
}