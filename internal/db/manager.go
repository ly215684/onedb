// Package db 维护活动连接，并把请求分派给各数据库驱动。
package db

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ly215684/onedb/internal/drivers"
	"github.com/ly215684/onedb/internal/model"
	"github.com/ly215684/onedb/internal/tunnel"
)

const maxERNodes = 20

// ActiveConnection 是一条已建立的连接。
type ActiveConnection struct {
	config     model.ConnectionConfig
	relational drivers.RelationalDriver
	mongo      *drivers.Mongo
	redis      *drivers.Redis
	tunnel     *tunnel.Handle
}

// Manager 管理所有活动连接。
type Manager struct {
	mu    sync.RWMutex
	conns map[string]*ActiveConnection
}

// NewManager 创建一个 Manager。
func NewManager() *Manager {
	return &Manager{conns: map[string]*ActiveConnection{}}
}

func defaultPort(t model.DbType) int { return model.DefaultPort(t) }

func now() time.Time { return time.Now() }

func elapsed(start time.Time) int64 { return time.Since(start).Milliseconds() }

func (m *Manager) resolveEndpoint(ctx context.Context, cfg model.ConnectionConfig) (string, int, *tunnel.Handle, error) {
	host := cfg.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfg.Port
	if port == 0 {
		port = defaultPort(cfg.Type)
	}
	if cfg.SSH != nil && cfg.SSH.Enabled {
		h, err := tunnel.Open(*cfg.SSH, host, port)
		if err != nil {
			return "", 0, nil, err
		}
		return "127.0.0.1", h.LocalPort, h, nil
	}
	return host, port, nil, nil
}

func buildRelational(cfg model.ConnectionConfig, host string, port int) (drivers.RelationalDriver, error) {
	switch cfg.Type {
	case model.TypeMySQL:
		user := cfg.User
		if user == "" {
			user = "root"
		}
		return drivers.NewMySQL(host, port, user, cfg.Password, cfg.SSL), nil
	case model.TypePostgres:
		user := cfg.User
		if user == "" {
			user = "postgres"
		}
		return drivers.NewPostgres(host, port, user, cfg.Password, cfg.SSL), nil
	case model.TypeSQLite:
		path := cfg.Database
		if path == "" {
			path = host
		}
		return drivers.NewSQLite(path), nil
	default:
		return nil, errors.New("非关系型数据库")
	}
}

func mongoURI(cfg model.ConnectionConfig) string {
	if cfg.Type == model.TypeMongoSRV && cfg.SrvURL != "" {
		return cfg.SrvURL
	}
	host := cfg.Host
	if host == "" {
		host = "127.0.0.1"
	}
	if cfg.Type == model.TypeMongoSRV {
		u := url.URL{Scheme: "mongodb+srv", Host: host}
		if cfg.User != "" {
			u.User = url.UserPassword(cfg.User, cfg.Password)
		}
		return u.String()
	}
	port := cfg.Port
	if port == 0 {
		port = 27017
	}
	u := url.URL{Scheme: "mongodb", Host: net.JoinHostPort(host, strconv.Itoa(port))}
	if cfg.User != "" {
		u.User = url.UserPassword(cfg.User, cfg.Password)
	}
	return u.String()
}

// Test 建立临时连接并返回版本号，失败时返回 Ok=false 而不抛错。
func (m *Manager) Test(ctx context.Context, cfg model.ConnectionConfig) model.TestResult {
	start := now()
	host, port, handle, err := m.resolveEndpoint(ctx, cfg)
	if handle != nil {
		defer handle.Close()
	}
	if err != nil {
		return model.TestResult{OK: false, Message: err.Error()}
	}
	version, err := m.probe(ctx, cfg, host, port)
	if err != nil {
		return model.TestResult{OK: false, Message: err.Error()}
	}
	return model.TestResult{OK: true, Message: "连接成功", LatencyMs: elapsed(start), ServerVersion: version}
}

func (m *Manager) probe(ctx context.Context, cfg model.ConnectionConfig, host string, port int) (string, error) {
	switch cfg.Type {
	case model.TypeMongo, model.TypeMongoSRV:
		client, err := drivers.NewMongo(ctx, mongoURI(cfg))
		if err != nil {
			return "", err
		}
		defer client.Close()
		return client.ServerVersion(ctx)
	case model.TypeRedis:
		client := drivers.NewRedis(host, port, cfg.Password)
		defer client.Close()
		return client.ServerVersion(ctx)
	default:
		d, err := buildRelational(cfg, host, port)
		if err != nil {
			return "", err
		}
		defer d.Close()
		return d.ServerVersion(ctx)
	}
}

// Connect 建立连接，返回服务端版本。
func (m *Manager) Connect(ctx context.Context, cfg model.ConnectionConfig) (model.ConnectResult, error) {
	m.Disconnect(cfg.ID)
	host, port, handle, err := m.resolveEndpoint(ctx, cfg)
	if err != nil {
		return model.ConnectResult{}, err
	}
	active := &ActiveConnection{config: cfg, tunnel: handle}
	closeOnError := func() {
		if handle != nil {
			handle.Close()
		}
	}

	switch cfg.Type {
	case model.TypeMongo, model.TypeMongoSRV:
		client, err := drivers.NewMongo(ctx, mongoURI(cfg))
		if err != nil {
			closeOnError()
			return model.ConnectResult{}, err
		}
		active.mongo = client
	case model.TypeRedis:
		active.redis = drivers.NewRedis(host, port, cfg.Password)
	default:
		d, err := buildRelational(cfg, host, port)
		if err != nil {
			closeOnError()
			return model.ConnectResult{}, err
		}
		active.relational = d
	}

	var version string
	switch {
	case active.relational != nil:
		version, err = active.relational.ServerVersion(ctx)
	case active.mongo != nil:
		version, err = active.mongo.ServerVersion(ctx)
	case active.redis != nil:
		version, err = active.redis.ServerVersion(ctx)
	}
	if err != nil {
		m.closeActive(active)
		return model.ConnectResult{}, err
	}

	m.mu.Lock()
	m.conns[cfg.ID] = active
	m.mu.Unlock()
	return model.ConnectResult{Version: version}, nil
}

func (m *Manager) closeActive(active *ActiveConnection) {
	if active.relational != nil {
		_ = active.relational.Close()
	}
	if active.mongo != nil {
		_ = active.mongo.Close()
	}
	if active.redis != nil {
		_ = active.redis.Close()
	}
	if active.tunnel != nil {
		active.tunnel.Close()
	}
}

func (m *Manager) get(id string) (*ActiveConnection, error) {
	m.mu.RLock()
	active, ok := m.conns[id]
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("连接未建立，请先连接")
	}
	return active, nil
}

func (m *Manager) relational(id string) (*ActiveConnection, drivers.RelationalDriver, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, nil, err
	}
	if active.relational == nil {
		return nil, nil, errors.New("该连接不支持 SQL 查询")
	}
	return active, active.relational, nil
}

// Disconnect 断开并释放连接。
func (m *Manager) Disconnect(id string) {
	m.mu.Lock()
	active, ok := m.conns[id]
	delete(m.conns, id)
	m.mu.Unlock()
	if ok {
		m.closeActive(active)
	}
}

// IsConnected 判断连接是否在线。
func (m *Manager) IsConnected(id string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.conns[id]
	return ok
}

// CloseAll 断开所有连接。
func (m *Manager) CloseAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.conns))
	for id := range m.conns {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Disconnect(id)
	}
}

// ---- 树 ----

// ListDatabases 返回数据库列表。
func (m *Manager) ListDatabases(ctx context.Context, id string) ([]string, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if active.relational != nil {
		return active.relational.ListDatabases(ctx)
	}
	if active.mongo != nil {
		return active.mongo.ListDatabases(ctx)
	}
	return []string{}, nil
}

// ListSchemas 返回 schema 列表。
func (m *Manager) ListSchemas(ctx context.Context, id, database string) ([]string, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if active.relational == nil {
		return []string{}, nil
	}
	return active.relational.ListSchemas(ctx, database)
}

// ListTables 返回表列表。
func (m *Manager) ListTables(ctx context.Context, id, database, schema string) ([]string, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if active.relational == nil {
		return []string{}, nil
	}
	return active.relational.ListTables(ctx, database, schema)
}

// ListObjects 列出指定类别的数据库对象。
func (m *Manager) ListObjects(ctx context.Context, id, database, schema string, kind model.ObjectKind) ([]model.DbObject, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return nil, errors.New("该连接不支持对象浏览")
	}
	return d.ListObjects(ctx, database, schema, kind)
}

// SearchObjects 按关键字搜索表与列。
func (m *Manager) SearchObjects(ctx context.Context, id, database, schema, keyword string) ([]model.DbObject, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return nil, errors.New("该连接不支持对象搜索")
	}
	return d.SearchObjects(ctx, database, schema, keyword)
}

// GetObjectDDL 返回对象定义。
func (m *Manager) GetObjectDDL(ctx context.Context, id, database, schema string, kind model.ObjectKind, name string) (string, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return "", err
	}
	return d.GetObjectDDL(ctx, database, schema, kind, name)
}

// DropObject 删除一个数据库对象。
func (m *Manager) DropObject(ctx context.Context, id, database, schema string, kind model.ObjectKind, name string) error {
	_, d, err := m.relational(id)
	if err != nil {
		return err
	}
	return d.DropObject(ctx, database, schema, kind, name)
}

// Explain 返回执行计划。
func (m *Manager) Explain(ctx context.Context, id, database, schema, statement string) (model.QueryResult, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return model.QueryResult{}, err
	}
	return d.Explain(ctx, database, schema, statement)
}

// Catalog 返回表与列元数据。
func (m *Manager) Catalog(ctx context.Context, id, database, schema string) (model.Catalog, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return model.Catalog{}, err
	}
	return d.Catalog(ctx, database, schema)
}

// ExecDDL 依次执行 DDL 语句。
func (m *Manager) ExecDDL(ctx context.Context, id, database, schema string, statements []string) error {
	_, d, err := m.relational(id)
	if err != nil {
		return err
	}
	return d.ExecDDL(ctx, database, schema, statements)
}

// ListCollections 返回集合列表。
func (m *Manager) ListCollections(ctx context.Context, id, database string) ([]string, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if active.mongo == nil {
		return []string{}, nil
	}
	return active.mongo.ListCollections(ctx, database)
}

// ListIndexes 返回索引列表。
func (m *Manager) ListIndexes(ctx context.Context, id, database, collection string) ([]string, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if active.mongo == nil {
		return []string{}, nil
	}
	return active.mongo.ListIndexes(ctx, database, collection)
}

// ---- SQL ----

// Query 执行 SQL 查询。
func (m *Manager) Query(ctx context.Context, id string, req model.QueryRequest) (model.QueryResult, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return model.QueryResult{}, err
	}
	return d.Query(ctx, req.Database, req.Schema, req.SQL, req.Limit)
}

// GetTableSchema 读取表结构。
func (m *Manager) GetTableSchema(ctx context.Context, id, database, schema, table string) (model.TableSchema, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return model.TableSchema{}, err
	}
	return d.GetTableSchema(ctx, database, schema, table)
}

// ApplySchemaChange 应用结构变更，返回执行的语句列表。
func (m *Manager) ApplySchemaChange(ctx context.Context, id string, change model.SchemaChange) ([]string, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return nil, err
	}
	statements := d.BuildAlterDDL(change.Database, change.Schema, change.Original, change.Modified)
	for _, statement := range statements {
		if strings.HasPrefix(strings.TrimSpace(statement), "--") {
			continue
		}
		if _, err := d.Query(ctx, change.Database, change.Schema, statement, 0); err != nil {
			return nil, err
		}
	}
	return statements, nil
}

// ApplyDataChanges 应用数据变更，返回受影响行数。
func (m *Manager) ApplyDataChanges(ctx context.Context, id, database, schema, table string, changes []model.PendingChange) (int64, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return 0, err
	}
	if len(changes) == 0 {
		return 0, nil
	}
	statements := make([]string, 0, len(changes))
	for _, change := range changes {
		statements = append(statements, d.BuildDataDML(database, schema, table, change.Kind, change.PK, change.Column, change.Value, change.Row))
	}
	return d.RunBatch(ctx, database, schema, statements)
}

// InsertRows 批量插入数据，在单个事务内提交。
func (m *Manager) InsertRows(ctx context.Context, id, database, schema, table string, columns []string, rows [][]any) (int64, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	statements := make([]string, 0, len(rows))
	for _, row := range rows {
		values := make(map[string]any, len(columns))
		for i, column := range columns {
			if i < len(row) {
				values[column] = row[i]
			}
		}
		statements = append(statements, d.BuildDataDML(database, schema, table, model.ChangeInsert, nil, "", nil, values))
	}
	return d.RunBatch(ctx, database, schema, statements)
}

// PreviewDataDML 生成数据变更语句但不执行。
func (m *Manager) PreviewDataDML(ctx context.Context, id, database, schema, table string, changes []model.PendingChange) ([]string, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(changes))
	for _, change := range changes {
		out = append(out, d.BuildDataDML(database, schema, table, change.Kind, change.PK, change.Column, change.Value, change.Row))
	}
	return out, nil
}

// DiffTableSchema 对比两张表结构，返回把 fromTable 调整为 toTable 所需的 DDL。
func (m *Manager) DiffTableSchema(ctx context.Context, id, database, schema, fromTable, toTable string) ([]string, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return nil, err
	}
	from, err := d.GetTableSchema(ctx, database, schema, fromTable)
	if err != nil {
		return nil, err
	}
	to, err := d.GetTableSchema(ctx, database, schema, toTable)
	if err != nil {
		return nil, err
	}
	// 生成针对 fromTable 的变更，使其结构与 toTable 一致
	target := to
	target.Table = fromTable
	if target.Schema == "" {
		target.Schema = from.Schema
	}
	return d.BuildAlterDDL(database, schema, from, target), nil
}

// GetERDiagram 生成 ER 图（最多 20 张表）。
func (m *Manager) GetERDiagram(ctx context.Context, id, database, schema string) (model.ERDiagram, error) {
	_, d, err := m.relational(id)
	if err != nil {
		return model.ERDiagram{}, err
	}
	tables, err := d.ListTables(ctx, database, schema)
	if err != nil {
		return model.ERDiagram{}, err
	}
	if len(tables) > maxERNodes {
		tables = tables[:maxERNodes]
	}
	known := map[string]bool{}
	for _, t := range tables {
		known[t] = true
	}
	diagram := model.ERDiagram{Nodes: []model.ERNode{}, Edges: []model.EREdge{}}
	for _, t := range tables {
		schemaInfo, err := d.GetTableSchema(ctx, database, schema, t)
		if err != nil {
			return model.ERDiagram{}, err
		}
		diagram.Nodes = append(diagram.Nodes, model.ERNode{ID: t, Table: t, Schema: schema, Columns: schemaInfo.Columns})
		for _, fk := range schemaInfo.ForeignKeys {
			if known[fk.RefTable] {
				diagram.Edges = append(diagram.Edges, model.EREdge{
					ID:         fmt.Sprintf("%s.%s-%s", t, fk.Column, fk.RefTable),
					From:       t,
					FromColumn: fk.Column,
					To:         fk.RefTable,
					ToColumn:   fk.RefColumn,
				})
			}
		}
	}
	return diagram, nil
}

// ---- 库表管理 ----

// CreateDatabase 创建数据库。
func (m *Manager) CreateDatabase(ctx context.Context, id, name string) error {
	_, d, err := m.relational(id)
	if err != nil {
		return errors.New("该连接不支持创建数据库")
	}
	return d.CreateDatabase(ctx, name)
}

// DropDatabase 删除数据库。
func (m *Manager) DropDatabase(ctx context.Context, id, database string) error {
	active, err := m.get(id)
	if err != nil {
		return err
	}
	if active.relational != nil {
		return active.relational.DropDatabase(ctx, database)
	}
	if active.mongo != nil {
		return active.mongo.DropDatabase(ctx, database)
	}
	return errors.New("该连接不支持删除数据库")
}

// CreateTable 创建数据表。
func (m *Manager) CreateTable(ctx context.Context, id, database, schema string, spec model.CreateTableSpec) error {
	_, d, err := m.relational(id)
	if err != nil {
		return errors.New("该连接不支持创建数据表")
	}
	return d.CreateTable(ctx, database, schema, spec)
}

// DropTable 删除数据表。
func (m *Manager) DropTable(ctx context.Context, id, database, schema, table string) error {
	_, d, err := m.relational(id)
	if err != nil {
		return errors.New("该连接不支持删除数据表")
	}
	return d.DropTable(ctx, database, schema, table)
}

// TruncateTable 清空数据表。
func (m *Manager) TruncateTable(ctx context.Context, id, database, schema, table string) error {
	_, d, err := m.relational(id)
	if err != nil {
		return errors.New("该连接不支持清空数据表")
	}
	return d.TruncateTable(ctx, database, schema, table)
}

// RenameTable 重命名数据表。
func (m *Manager) RenameTable(ctx context.Context, id, database, schema, oldName, newName string) error {
	_, d, err := m.relational(id)
	if err != nil {
		return errors.New("该连接不支持重命名数据表")
	}
	return d.RenameTable(ctx, database, schema, oldName, newName)
}

// CreateCollection 创建集合。
func (m *Manager) CreateCollection(ctx context.Context, id, database, name string) error {
	active, err := m.get(id)
	if err != nil {
		return err
	}
	if active.mongo == nil {
		return errors.New("该连接不支持创建集合")
	}
	return active.mongo.CreateCollection(ctx, database, name)
}

// DropCollection 删除集合。
func (m *Manager) DropCollection(ctx context.Context, id, database, name string) error {
	active, err := m.get(id)
	if err != nil {
		return err
	}
	if active.mongo == nil {
		return errors.New("该连接不支持删除集合")
	}
	return active.mongo.DropCollection(ctx, database, name)
}

// ClearCollection 清空集合。
func (m *Manager) ClearCollection(ctx context.Context, id, database, name string) error {
	active, err := m.get(id)
	if err != nil {
		return err
	}
	if active.mongo == nil {
		return errors.New("该连接不支持清空集合")
	}
	return active.mongo.ClearCollection(ctx, database, name)
}

// RenameCollection 重命名集合。
func (m *Manager) RenameCollection(ctx context.Context, id, database, oldName, newName string) error {
	active, err := m.get(id)
	if err != nil {
		return err
	}
	if active.mongo == nil {
		return errors.New("该连接不支持重命名集合")
	}
	return active.mongo.RenameCollection(ctx, database, oldName, newName)
}

// ---- Mongo ----

// MongoFind 查询文档。
func (m *Manager) MongoFind(ctx context.Context, id, database, collection, filter string, page, pageSize int) (model.MongoDocResult, error) {
	active, err := m.get(id)
	if err != nil {
		return model.MongoDocResult{}, err
	}
	if active.mongo == nil {
		return model.MongoDocResult{}, errors.New("不支持")
	}
	return active.mongo.FindDocuments(ctx, database, collection, filter, page, pageSize)
}

// MongoCount 统计文档数。
func (m *Manager) MongoCount(ctx context.Context, id, database, collection string) (int64, error) {
	active, err := m.get(id)
	if err != nil {
		return 0, err
	}
	if active.mongo == nil {
		return 0, nil
	}
	return active.mongo.CountDocuments(ctx, database, collection)
}

// MongoInsert 插入文档。
func (m *Manager) MongoInsert(ctx context.Context, id, database, collection, docJSON string) (string, error) {
	active, err := m.get(id)
	if err != nil {
		return "", err
	}
	if active.mongo == nil {
		return "", errors.New("不支持")
	}
	return active.mongo.InsertDocument(ctx, database, collection, docJSON)
}

// MongoUpdateField 更新文档字段。
func (m *Manager) MongoUpdateField(ctx context.Context, id, database, collection, docID, field, valueJSON string) (int64, error) {
	active, err := m.get(id)
	if err != nil {
		return 0, err
	}
	if active.mongo == nil {
		return 0, errors.New("不支持")
	}
	return active.mongo.UpdateDocumentField(ctx, database, collection, docID, field, valueJSON)
}

// MongoDelete 删除文档。
func (m *Manager) MongoDelete(ctx context.Context, id, database, collection, docID string) (int64, error) {
	active, err := m.get(id)
	if err != nil {
		return 0, err
	}
	if active.mongo == nil {
		return 0, errors.New("不支持")
	}
	return active.mongo.DeleteDocument(ctx, database, collection, docID)
}

// ---- Redis ----

// RedisScan 扫描键。
func (m *Manager) RedisScan(ctx context.Context, id string, dbIndex int, pattern string) ([]model.RedisKeyInfo, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if active.redis == nil {
		return nil, errors.New("不支持")
	}
	return active.redis.ScanKeys(ctx, dbIndex, pattern)
}

// RedisValue 读取键值。
func (m *Manager) RedisValue(ctx context.Context, id string, dbIndex int, key string) (model.RedisValue, error) {
	active, err := m.get(id)
	if err != nil {
		return model.RedisValue{}, err
	}
	if active.redis == nil {
		return model.RedisValue{}, errors.New("不支持")
	}
	return active.redis.KeyInfo(ctx, dbIndex, key)
}

// RedisSet 写入字符串键。
func (m *Manager) RedisSet(ctx context.Context, id string, dbIndex int, key, value string, ttl int) error {
	active, err := m.get(id)
	if err != nil {
		return err
	}
	if active.redis == nil {
		return errors.New("不支持")
	}
	return active.redis.SetString(ctx, dbIndex, key, value, ttl)
}

// RedisDelete 删除键。
func (m *Manager) RedisDelete(ctx context.Context, id string, dbIndex int, key string) (int64, error) {
	active, err := m.get(id)
	if err != nil {
		return 0, err
	}
	if active.redis == nil {
		return 0, errors.New("不支持")
	}
	return active.redis.DeleteKey(ctx, dbIndex, key)
}

// RedisStats 返回键数量与内存占用。
func (m *Manager) RedisStats(ctx context.Context, id string, dbIndex int) (int64, string, error) {
	active, err := m.get(id)
	if err != nil {
		return 0, "", err
	}
	if active.redis == nil {
		return 0, "", errors.New("不支持")
	}
	return active.redis.DBStats(ctx, dbIndex)
}

func (m *Manager) redisOf(id string) (*drivers.Redis, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if active.redis == nil {
		return nil, errors.New("不支持")
	}
	return active.redis, nil
}

func (m *Manager) mongoOf(id string) (*drivers.Mongo, error) {
	active, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if active.mongo == nil {
		return nil, errors.New("不支持")
	}
	return active.mongo, nil
}

// RedisCommand 执行原始 Redis 命令。
func (m *Manager) RedisCommand(ctx context.Context, id string, dbIndex int, command string) (model.RedisCommandResult, error) {
	r, err := m.redisOf(id)
	if err != nil {
		return model.RedisCommandResult{}, err
	}
	return r.Command(ctx, dbIndex, command)
}

// RedisRename 重命名键。
func (m *Manager) RedisRename(ctx context.Context, id string, dbIndex int, key, newKey string) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.Rename(ctx, dbIndex, key, newKey)
}

// RedisExpire 设置键 TTL。
func (m *Manager) RedisExpire(ctx context.Context, id string, dbIndex int, key string, ttl int) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.Expire(ctx, dbIndex, key, ttl)
}

// RedisHashSet 写入 hash 字段。
func (m *Manager) RedisHashSet(ctx context.Context, id string, dbIndex int, key, field, value string) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.HashSet(ctx, dbIndex, key, field, value)
}

// RedisHashDelete 删除 hash 字段。
func (m *Manager) RedisHashDelete(ctx context.Context, id string, dbIndex int, key, field string) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.HashDelete(ctx, dbIndex, key, field)
}

// RedisListPush 追加 list 元素。
func (m *Manager) RedisListPush(ctx context.Context, id string, dbIndex int, key, value string) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.ListPush(ctx, dbIndex, key, value)
}

// RedisListSet 按索引修改 list 元素。
func (m *Manager) RedisListSet(ctx context.Context, id string, dbIndex int, key string, index int, value string) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.ListSet(ctx, dbIndex, key, index, value)
}

// RedisListRemove 删除指定索引的 list 元素。
func (m *Manager) RedisListRemove(ctx context.Context, id string, dbIndex int, key string, index int) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.ListRemove(ctx, dbIndex, key, index)
}

// RedisSetAdd 添加 set 成员。
func (m *Manager) RedisSetAdd(ctx context.Context, id string, dbIndex int, key, member string) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.SetAdd(ctx, dbIndex, key, member)
}

// RedisSetRemove 删除 set 成员。
func (m *Manager) RedisSetRemove(ctx context.Context, id string, dbIndex int, key, member string) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.SetRemove(ctx, dbIndex, key, member)
}

// RedisZAdd 添加 zset 成员。
func (m *Manager) RedisZAdd(ctx context.Context, id string, dbIndex int, key, member string, score float64) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.ZAdd(ctx, dbIndex, key, member, score)
}

// RedisZRemove 删除 zset 成员。
func (m *Manager) RedisZRemove(ctx context.Context, id string, dbIndex int, key, member string) error {
	r, err := m.redisOf(id)
	if err != nil {
		return err
	}
	return r.ZRemove(ctx, dbIndex, key, member)
}

// RedisDeletePattern 删除匹配的键。
func (m *Manager) RedisDeletePattern(ctx context.Context, id string, dbIndex int, pattern string) (int64, error) {
	r, err := m.redisOf(id)
	if err != nil {
		return 0, err
	}
	return r.DeletePattern(ctx, dbIndex, pattern)
}

// MongoReplace 整体替换文档。
func (m *Manager) MongoReplace(ctx context.Context, id, database, collection, docID, docJSON string) (int64, error) {
	client, err := m.mongoOf(id)
	if err != nil {
		return 0, err
	}
	return client.ReplaceDocument(ctx, database, collection, docID, docJSON)
}

// MongoIndexes 列出索引。
func (m *Manager) MongoIndexes(ctx context.Context, id, database, collection string) ([]model.MongoIndexDef, error) {
	client, err := m.mongoOf(id)
	if err != nil {
		return nil, err
	}
	return client.Indexes(ctx, database, collection)
}

// MongoCreateIndex 创建索引。
func (m *Manager) MongoCreateIndex(ctx context.Context, id, database, collection, keysJSON string, unique bool) error {
	client, err := m.mongoOf(id)
	if err != nil {
		return err
	}
	return client.CreateIndex(ctx, database, collection, keysJSON, unique)
}

// MongoDropIndex 删除索引。
func (m *Manager) MongoDropIndex(ctx context.Context, id, database, collection, name string) error {
	client, err := m.mongoOf(id)
	if err != nil {
		return err
	}
	return client.DropIndex(ctx, database, collection, name)
}

// MongoAggregate 执行聚合管道。
func (m *Manager) MongoAggregate(ctx context.Context, id, database, collection, pipelineJSON string, limit int) (model.QueryResult, error) {
	client, err := m.mongoOf(id)
	if err != nil {
		return model.QueryResult{}, err
	}
	return client.Aggregate(ctx, database, collection, pipelineJSON, limit)
}