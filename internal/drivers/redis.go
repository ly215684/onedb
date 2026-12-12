package drivers

import (
	"context"
	"net"
	"regexp"
	"strconv"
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