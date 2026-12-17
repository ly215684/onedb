package drivers

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ly215684/onedb/internal/model"
)

// Redis 是 Redis 驱动，按 db 编号缓存客户端。
type Redis struct {
	addr     string
	password string

	mu      sync.Mutex
	clients map[int]*redis.Client
}

// NewRedis 创建一个 Redis 驱动。
func NewRedis(host string, port int, password string) *Redis {
	return &Redis{
		addr:     net.JoinHostPort(host, strconv.Itoa(port)),
		password: password,
		clients:  map[int]*redis.Client{},
	}
}

func (r *Redis) client(db int) *redis.Client {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.clients[db]; ok {
		return c
	}
	c := redis.NewClient(&redis.Options{Addr: r.addr, Password: r.password, DB: db})
	r.clients[db] = c
	return c
}

// ServerVersion 返回 Redis 版本。
func (r *Redis) ServerVersion(ctx context.Context) (string, error) {
	info, err := r.client(0).Info(ctx, "server").Result()
	if err != nil {
		return "", err
	}
	if m := redisVersionRe.FindStringSubmatch(info); len(m) > 1 {
		return "Redis " + m[1], nil
	}
	return "Redis", nil
}

var (
	redisVersionRe      = regexp.MustCompile(`redis_version:([\d.]+)`)
	redisSerializedSize = regexp.MustCompile(`Serialized length:(\d+)`)
	redisUsedMemory     = regexp.MustCompile(`used_memory_human:([\d.]+[KMGT]?B)`)
)

// ScanKeys 扫描匹配的键，最多返回 500 条详情。
func (r *Redis) ScanKeys(ctx context.Context, db int, pattern string) ([]model.RedisKeyInfo, error) {
	c := r.client(db)
	if pattern == "" {
		pattern = "*"
	}
	keys := []string{}
	var cursor uint64
	for {
		batch, next, err := c.Scan(ctx, cursor, pattern, 200).Result()
		if err != nil {
			return nil, err
		}
		cursor = next
		keys = append(keys, batch...)
		if len(keys) > 1000 {
			break
		}
		if cursor == 0 {
			break
		}
	}

	limit := len(keys)
	if limit > 500 {
		limit = 500
	}
	out := make([]model.RedisKeyInfo, 0, limit)
	for _, key := range keys[:limit] {
		keyType, _ := c.Type(ctx, key).Result()
		ttl, _ := c.TTL(ctx, key).Result()
		pttl, _ := c.PTTL(ctx, key).Result()

		var size int64
		if dbg, err := c.Do(ctx, "DEBUG", "OBJECT", key).Text(); err == nil {
			if m := redisSerializedSize.FindStringSubmatch(dbg); len(m) > 1 {
				if n, convErr := strconv.ParseInt(m[1], 10, 64); convErr == nil {
					size = n
				}
			}
		}
		if size == 0 && pttl > 0 {
			size = 1
		}
		out = append(out, model.RedisKeyInfo{
			Key:  key,
			Type: keyType,
			TTL:  int64(ttl / time.Second),
			Size: size,
		})
	}
	return out, nil
}

// KeyInfo 读取一个键的类型、TTL 与值。
func (r *Redis) KeyInfo(ctx context.Context, db int, key string) (model.RedisValue, error) {
	c := r.client(db)
	keyType, err := c.Type(ctx, key).Result()
	if err != nil {
		return model.RedisValue{}, err
	}
	ttl, _ := c.TTL(ctx, key).Result()

	var value any
	switch keyType {
	case "string":
		v, err := c.Get(ctx, key).Result()
		if err != nil && err != redis.Nil {
			return model.RedisValue{}, err
		}
		value = v
	case "hash":
		v, err := c.HGetAll(ctx, key).Result()
		if err != nil && err != redis.Nil {
			return model.RedisValue{}, err
		}
		value = v
	case "list":
		v, err := c.LRange(ctx, key, 0, 199).Result()
		if err != nil && err != redis.Nil {
			return model.RedisValue{}, err
		}
		value = v
	case "set":
		v, err := c.SMembers(ctx, key).Result()
		if err != nil && err != redis.Nil {
			return model.RedisValue{}, err
		}
		value = v
	case "zset":
		v, err := c.ZRangeWithScores(ctx, key, 0, 199).Result()
		if err != nil && err != redis.Nil {
			return model.RedisValue{}, err
		}
		flat := make([]string, 0, len(v)*2)
		for _, z := range v {
			flat = append(flat, z.Member.(string), strconv.FormatFloat(z.Score, 'f', -1, 64))
		}
		value = flat
	default:
		value = ""
	}
	return model.RedisValue{Key: key, Type: keyType, TTL: int64(ttl / time.Second), Value: value}, nil
}

// SetString 写入一个字符串键。
func (r *Redis) SetString(ctx context.Context, db int, key, value string, ttl int) error {
	c := r.client(db)
	if ttl > 0 {
		return c.Set(ctx, key, value, time.Duration(ttl)*time.Second).Err()
	}
	return c.Set(ctx, key, value, 0).Err()
}

// DeleteKey 删除一个键。
func (r *Redis) DeleteKey(ctx context.Context, db int, key string) (int64, error) {
	return r.client(db).Del(ctx, key).Result()
}

// DBStats 返回键数量与内存占用。
func (r *Redis) DBStats(ctx context.Context, db int) (int64, string, error) {
	c := r.client(db)
	keys, err := c.DBSize(ctx).Result()
	if err != nil {
		return 0, "", err
	}
	memory := "-"
	if info, err := c.Info(ctx, "memory").Result(); err == nil {
		if m := redisUsedMemory.FindStringSubmatch(info); len(m) > 1 {
			memory = m[1]
		}
	}
	return keys, memory, nil
}

// ---- 全类型编辑与命令台 ----

// Command 执行一条原始 Redis 命令。
func (r *Redis) Command(ctx context.Context, db int, command string) (model.RedisCommandResult, error) {
	args := splitCommand(command)
	if len(args) == 0 {
		return model.RedisCommandResult{}, fmt.Errorf("请输入 Redis 命令")
	}
	params := make([]any, len(args))
	for i, a := range args {
		params[i] = a
	}
	res, err := r.client(db).Do(ctx, params...).Result()
	if err != nil {
		return model.RedisCommandResult{}, err
	}
	return redisResult(res), nil
}

// splitCommand 按空格切分命令，支持单双引号包裹。
func splitCommand(input string) []string {
	out := []string{}
	var b strings.Builder
	var quote rune
	inToken := false
	for _, ch := range input {
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
				continue
			}
			b.WriteRune(ch)
		case ch == '\'' || ch == '"':
			quote = ch
			inToken = true
		case ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n':
			if inToken {
				out = append(out, b.String())
				b.Reset()
				inToken = false
			}
		default:
			b.WriteRune(ch)
			inToken = true
		}
	}
	if inToken {
		out = append(out, b.String())
	}
	return out
}

func redisResult(v any) model.RedisCommandResult {
	switch val := v.(type) {
	case nil:
		return model.RedisCommandResult{Type: "string", Value: ""}
	case string:
		return model.RedisCommandResult{Type: "string", Value: val}
	case int64:
		return model.RedisCommandResult{Type: "number", Value: val}
	case []any:
		items := make([]any, 0, len(val))
		for _, item := range val {
			items = append(items, redisFlatValue(item))
		}
		return model.RedisCommandResult{Type: "array", Value: items}
	case map[any]any:
		out := map[string]any{}
		for k, item := range val {
			out[fmt.Sprintf("%v", k)] = redisFlatValue(item)
		}
		return model.RedisCommandResult{Type: "map", Value: out}
	default:
		return model.RedisCommandResult{Type: "string", Value: fmt.Sprintf("%v", val)}
	}
}

func redisFlatValue(v any) any {
	switch val := v.(type) {
	case []byte:
		return string(val)
	case []any:
		out := make([]any, 0, len(val))
		for _, item := range val {
			out = append(out, redisFlatValue(item))
		}
		return out
	case map[any]any:
		out := map[string]any{}
		for k, item := range val {
			out[fmt.Sprintf("%v", k)] = redisFlatValue(item)
		}
		return out
	default:
		return val
	}
}

// Rename 重命名键。
func (r *Redis) Rename(ctx context.Context, db int, key, newKey string) error {
	return r.client(db).Rename(ctx, key, newKey).Err()
}

// Expire 设置键的 TTL，ttl<=0 表示永久。
func (r *Redis) Expire(ctx context.Context, db int, key string, ttl int) error {
	c := r.client(db)
	if ttl <= 0 {
		return c.Persist(ctx, key).Err()
	}
	return c.Expire(ctx, key, time.Duration(ttl)*time.Second).Err()
}

// HashSet 写入 hash 字段。
func (r *Redis) HashSet(ctx context.Context, db int, key, field, value string) error {
	return r.client(db).HSet(ctx, key, field, value).Err()
}

// HashDelete 删除 hash 字段。
func (r *Redis) HashDelete(ctx context.Context, db int, key, field string) error {
	return r.client(db).HDel(ctx, key, field).Err()
}

// ListPush 追加 list 元素。
func (r *Redis) ListPush(ctx context.Context, db int, key, value string) error {
	return r.client(db).RPush(ctx, key, value).Err()
}

// ListSet 按索引修改 list 元素。
func (r *Redis) ListSet(ctx context.Context, db int, key string, index int, value string) error {
	return r.client(db).LSet(ctx, key, int64(index), value).Err()
}

// ListRemove 删除指定索引的 list 元素。
func (r *Redis) ListRemove(ctx context.Context, db int, key string, index int) error {
	c := r.client(db)
	const tombstone = "__ONEDB_REMOVED__"
	if err := c.LSet(ctx, key, int64(index), tombstone).Err(); err != nil {
		return err
	}
	return c.LRem(ctx, key, 1, tombstone).Err()
}

// SetAdd 添加 set 成员。
func (r *Redis) SetAdd(ctx context.Context, db int, key, member string) error {
	return r.client(db).SAdd(ctx, key, member).Err()
}

// SetRemove 删除 set 成员。
func (r *Redis) SetRemove(ctx context.Context, db int, key, member string) error {
	return r.client(db).SRem(ctx, key, member).Err()
}

// ZAdd 添加 zset 成员。
func (r *Redis) ZAdd(ctx context.Context, db int, key, member string, score float64) error {
	return r.client(db).ZAdd(ctx, key, redis.Z{Score: score, Member: member}).Err()
}

// ZRemove 删除 zset 成员。
func (r *Redis) ZRemove(ctx context.Context, db int, key, member string) error {
	return r.client(db).ZRem(ctx, key, member).Err()
}

// DeletePattern 删除所有匹配的键，返回删除数量。
func (r *Redis) DeletePattern(ctx context.Context, db int, pattern string) (int64, error) {
	if pattern == "" {
		return 0, fmt.Errorf("请输入 MATCH 模式")
	}
	c := r.client(db)
	var cursor uint64
	var deleted int64
	for {
		keys, next, err := c.Scan(ctx, cursor, pattern, 200).Result()
		if err != nil {
			return deleted, err
		}
		cursor = next
		if len(keys) > 0 {
			n, err := c.Del(ctx, keys...).Result()
			if err != nil {
				return deleted, err
			}
			deleted += n
		}
		if cursor == 0 {
			break
		}
	}
	return deleted, nil
}

// Close 关闭所有客户端。
func (r *Redis) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var first error
	for db, c := range r.clients {
		if err := c.Close(); err != nil && first == nil {
			first = err
		}
		delete(r.clients, db)
	}
	return first
}