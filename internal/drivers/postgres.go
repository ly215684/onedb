package drivers

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/ly215684/onedb/internal/model"
)

// Postgres 是 PostgreSQL 驱动，按数据库缓存连接池，schema 通过 search_path 设置。
type Postgres struct {
	host     string
	port     int
	user     string
	password string
	ssl      bool

	mu    sync.Mutex
	pools map[string]*sql.DB
}

// NewPostgres 创建一个 PostgreSQL 驱动。
func NewPostgres(host string, port int, user, password string, ssl bool) *Postgres {
	return &Postgres{host: host, port: port, user: user, password: password, ssl: ssl, pools: map[string]*sql.DB{}}
}

func (p *Postgres) dsn(db string) string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(p.user, p.password),
		Host:   net.JoinHostPort(p.host, strconv.Itoa(p.port)),
		Path:   "/" + db,
	}
	q := url.Values{}
	if p.ssl {
		q.Set("sslmode", "require")
	} else {
		q.Set("sslmode", "disable")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (p *Postgres) pool(db string) (*sql.DB, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if existing, ok := p.pools[db]; ok {
		return existing, nil
	}
	conn, err := sql.Open("pgx", p.dsn(db))
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(5)
	conn.SetConnMaxLifetime(time.Hour)
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, err
	}
	p.pools[db] = conn
	return conn, nil
}

func (p *Postgres) schemaOf(schema string) string {
	if schema == "" {
		return "public"
	}
	return schema
}

// ServerVersion 返回服务端版本描述。
func (p *Postgres) ServerVersion(ctx context.Context) (string, error) {
	pool, err := p.pool("")
	if err != nil {
		return "", err
	}
	var v string
	if err := pool.QueryRowContext(ctx, "SELECT version()").Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

// ListDatabases 返回所有数据库。
func (p *Postgres) ListDatabases(ctx context.Context) ([]string, error) {
	pool, err := p.pool("")
	if err != nil {
		return nil, err
	}
	rows, err := pool.QueryContext(ctx, "SELECT datname FROM pg_database WHERE datistemplate = false ORDER BY datname")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// ListSchemas 返回数据库下的用户 schema。
func (p *Postgres) ListSchemas(ctx context.Context, db string) ([]string, error) {
	pool, err := p.pool(db)
	if err != nil {
		return nil, err
	}
	rows, err := pool.QueryContext(ctx,
		`SELECT schema_name FROM information_schema.schemata
		 WHERE schema_name NOT IN ('pg_catalog','information_schema') ORDER BY schema_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// ListTables 返回指定 schema 的基表。
func (p *Postgres) ListTables(ctx context.Context, db, schema string) ([]string, error) {
	pool, err := p.pool(db)
	if err != nil {
		return nil, err
	}
	rows, err := pool.QueryContext(ctx,
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = $1 AND table_type = 'BASE TABLE' ORDER BY table_name`, p.schemaOf(schema))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// Query 执行一条 SQL。
func (p *Postgres) Query(ctx context.Context, db, schema, statement string, limit int) (model.QueryResult, error) {
	start := time.Now()
	pool, err := p.pool(db)
	if err != nil {
		return model.QueryResult{}, err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return model.QueryResult{}, err
	}
	defer conn.Close()
	if schema != "" {
		if _, err := conn.ExecContext(ctx, "SET search_path TO "+p.QuoteIdent(schema)+", public"); err != nil {
			return model.QueryResult{}, err
		}
	}
	final := applyLimit(statement, limit)
	if !returnsRows(final) {
		res, err := conn.ExecContext(ctx, final)
		if err != nil {
			return model.QueryResult{}, err
		}
		affected, _ := res.RowsAffected()
		return model.QueryResult{
			Columns:      []string{},
			Rows:         [][]any{},
			AffectedRows: affected,
			DurationMs:   time.Since(start).Milliseconds(),
		}, nil
	}
	rows, err := conn.QueryContext(ctx, final)
	if err != nil {
		return model.QueryResult{}, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return model.QueryResult{}, err
	}
	result := model.QueryResult{Columns: cols, Rows: [][]any{}}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return model.QueryResult{}, err
		}
		row := make([]any, len(cols))
		for i := range vals {
			row[i] = normalizePostgres(vals[i])
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return model.QueryResult{}, err
	}
	result.RowCount = len(result.Rows)
	result.DurationMs = time.Since(start).Milliseconds()
	return result, nil
}

// GetTableSchema 读取表结构。
func (p *Postgres) GetTableSchema(ctx context.Context, db, schema, table string) (model.TableSchema, error) {
	pool, err := p.pool(db)
	if err != nil {
		return model.TableSchema{}, err
	}
	sc := p.schemaOf(schema)
	out := model.TableSchema{
		Table:       table,
		Schema:      sc,
		Columns:     []model.ColumnDef{},
		Indexes:     []model.IndexDef{},
		ForeignKeys: []model.ForeignKeyDef{},
	}

	colRows, err := pool.QueryContext(ctx,
		`SELECT column_name, data_type, udt_name, is_nullable, column_default
		 FROM information_schema.columns WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position`, sc, table)
	if err != nil {
		return model.TableSchema{}, err
	}
	type rawCol struct {
		name, dataType, udtName, isNullable string
		colDefault                          sql.NullString
	}
	rawCols := []rawCol{}
	for colRows.Next() {
		var rc rawCol
		if err := colRows.Scan(&rc.name, &rc.dataType, &rc.udtName, &rc.isNullable, &rc.colDefault); err != nil {
			colRows.Close()
			return model.TableSchema{}, err
		}
		rawCols = append(rawCols, rc)
	}
	colRows.Close()
	if err := colRows.Err(); err != nil {
		return model.TableSchema{}, err
	}

	idxRows, err := pool.QueryContext(ctx,
		`SELECT i.relname AS idxname, ix.indisunique, a.attname
		 FROM pg_class t
		 JOIN pg_index ix ON t.oid = ix.indrelid
		 JOIN pg_class i ON i.oid = ix.indexrelid
		 JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = ANY(ix.indkey)
		 JOIN pg_namespace n ON n.oid = t.relnamespace
		 WHERE t.relname = $1 AND n.nspname = $2`, table, sc)
	if err != nil {
		return model.TableSchema{}, err
	}
	idxMap := map[string]*model.IndexDef{}
	idxOrder := []string{}
	pkCols := map[string]bool{}
	for idxRows.Next() {
		var idxName, attName string
		var isUnique bool
		if err := idxRows.Scan(&idxName, &isUnique, &attName); err != nil {
			idxRows.Close()
			return model.TableSchema{}, err
		}
		item, ok := idxMap[idxName]
		if !ok {
			item = &model.IndexDef{Name: idxName, Columns: []string{}, Unique: isUnique, Type: "BTREE"}
			idxMap[idxName] = item
			idxOrder = append(idxOrder, idxName)
		}
		item.Columns = append(item.Columns, attName)
		if strings.HasSuffix(idxName, "_pkey") {
			pkCols[attName] = true
		}
	}
	idxRows.Close()
	if err := idxRows.Err(); err != nil {
		return model.TableSchema{}, err
	}

	fkRows, err := pool.QueryContext(ctx,
		`SELECT kcu.column_name, ccu.table_name AS foreign_table, ccu.column_name AS foreign_column,
		        rc.constraint_name, rc.delete_rule, rc.update_rule
		 FROM information_schema.table_constraints tc
		 JOIN information_schema.key_column_usage kcu ON tc.constraint_name = kcu.constraint_name
		 JOIN information_schema.constraint_column_usage ccu ON ccu.constraint_name = tc.constraint_name
		 JOIN information_schema.referential_constraints rc ON rc.constraint_name = tc.constraint_name
		 WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = $1 AND tc.table_name = $2`, sc, table)
	if err != nil {
		return model.TableSchema{}, err
	}
	for fkRows.Next() {
		var column, refTable, refColumn, name, deleteRule, updateRule string
		if err := fkRows.Scan(&column, &refTable, &refColumn, &name, &deleteRule, &updateRule); err != nil {
			fkRows.Close()
			return model.TableSchema{}, err
		}
		out.ForeignKeys = append(out.ForeignKeys, model.ForeignKeyDef{
			Name:      name,
			Column:    column,
			RefTable:  refTable,
			RefColumn: refColumn,
			OnDelete:  deleteRule,
			OnUpdate:  updateRule,
		})
	}
	fkRows.Close()
	if err := fkRows.Err(); err != nil {
		return model.TableSchema{}, err
	}

	for _, rc := range rawCols {
		colType := rc.dataType
		if rc.udtName == "int4" {
			colType = "integer"
		}
		out.Columns = append(out.Columns, model.ColumnDef{
			Name:         rc.name,
			Type:         colType,
			Nullable:     rc.isNullable == "YES",
			DefaultValue: ptrOrNil(rc.colDefault),
			IsPrimary:    pkCols[rc.name],
		})
	}
	for _, name := range idxOrder {
		out.Indexes = append(out.Indexes, *idxMap[name])
	}

	var comment sql.NullString
	_ = pool.QueryRowContext(ctx, `SELECT obj_description($1::regclass)`, p.QuoteIdent(sc)+"."+p.QuoteIdent(table)).Scan(&comment)
	out.Comment = comment.String
	return out, nil
}

func ptrOrNil(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

// QuoteIdent 用双引号包裹标识符。
func (p *Postgres) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func (p *Postgres) columnDDL(c model.ColumnDef) string {
	var b strings.Builder
	b.WriteString(p.QuoteIdent(c.Name))
	b.WriteString(" ")
	b.WriteString(c.Type)
	if !c.Nullable {
		b.WriteString(" NOT NULL")
	}
	if c.DefaultValue != nil && *c.DefaultValue != "" {
		b.WriteString(" DEFAULT ")
		b.WriteString(*c.DefaultValue)
	}
	return b.String()
}

// BuildAlterDDL 生成结构变更语句。
func (p *Postgres) BuildAlterDDL(db, schema string, original, modified model.TableSchema) []string {
	out := []string{}
	sc := p.schemaOf(schema)
	t := p.QuoteIdent(sc) + "." + p.QuoteIdent(modified.Table)
	origMap := map[string]model.ColumnDef{}
	for _, c := range original.Columns {
		origMap[c.Name] = c
	}
	modMap := map[string]model.ColumnDef{}
	for _, c := range modified.Columns {
		modMap[c.Name] = c
	}
	for _, c := range modified.Columns {
		if _, ok := origMap[c.Name]; !ok {
			out = append(out, "ALTER TABLE "+t+" ADD COLUMN "+p.columnDDL(c))
		}
	}
	for _, c := range original.Columns {
		if _, ok := modMap[c.Name]; !ok {
			out = append(out, "ALTER TABLE "+t+" DROP COLUMN "+p.QuoteIdent(c.Name))
		}
	}
	for _, c := range modified.Columns {
		o, ok := origMap[c.Name]
		if !ok {
			continue
		}
		if o.Type != c.Type {
			out = append(out, "ALTER TABLE "+t+" ALTER COLUMN "+p.QuoteIdent(c.Name)+" TYPE "+c.Type)
		}
		if o.Nullable != c.Nullable {
			action := "SET NOT NULL"
			if c.Nullable {
				action = "DROP NOT NULL"
			}
			out = append(out, "ALTER TABLE "+t+" ALTER COLUMN "+p.QuoteIdent(c.Name)+" "+action)
		}
		if !reflect.DeepEqual(o.DefaultValue, c.DefaultValue) {
			if c.DefaultValue == nil || *c.DefaultValue == "" {
				out = append(out, "ALTER TABLE "+t+" ALTER COLUMN "+p.QuoteIdent(c.Name)+" DROP DEFAULT")
			} else {
				out = append(out, "ALTER TABLE "+t+" ALTER COLUMN "+p.QuoteIdent(c.Name)+" SET DEFAULT "+*c.DefaultValue)
			}
		}
	}
	return out
}

// BuildDataDML 生成一条数据变更语句。
func (p *Postgres) BuildDataDML(db, schema, table string, kind model.PendingChangeKind, pk map[string]any, column string, value any, row map[string]any) string {
	t := p.QuoteIdent(p.schemaOf(schema)) + "." + p.QuoteIdent(table)
	where := buildWhere(pk, p.QuoteIdent, "TRUE", "FALSE")
	switch kind {
	case model.ChangeDelete:
		return "DELETE FROM " + t + " WHERE " + where
	case model.ChangeUpdate:
		return "UPDATE " + t + " SET " + p.QuoteIdent(column) + " = " + litSQL(value, "TRUE", "FALSE") + " WHERE " + where
	default:
		return buildInsert(t, row, p.QuoteIdent, "TRUE", "FALSE")
	}
}

// RunBatch 在事务内依次执行语句。
func (p *Postgres) RunBatch(ctx context.Context, db, schema string, statements []string) (int64, error) {
	pool, err := p.pool(db)
	if err != nil {
		return 0, err
	}
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	if schema != "" {
		if _, err := tx.ExecContext(ctx, "SET search_path TO "+p.QuoteIdent(schema)+", public"); err != nil {
			_ = tx.Rollback()
			return 0, err
		}
	}
	var total int64
	for _, statement := range statements {
		res, err := tx.ExecContext(ctx, statement)
		if err != nil {
			_ = tx.Rollback()
			return 0, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return total, nil
}

// CreateDatabase 创建数据库。
func (p *Postgres) CreateDatabase(ctx context.Context, name string) error {
	pool, err := p.pool("")
	if err != nil {
		return err
	}
	_, err = pool.ExecContext(ctx, "CREATE DATABASE "+p.QuoteIdent(name))
	return err
}

// DropDatabase 删除数据库。
func (p *Postgres) DropDatabase(ctx context.Context, name string) error {
	pool, err := p.pool("")
	if err != nil {
		return err
	}
	if _, err := pool.ExecContext(ctx, "DROP DATABASE IF EXISTS "+p.QuoteIdent(name)); err != nil {
		return err
	}
	p.mu.Lock()
	if cached, ok := p.pools[name]; ok {
		delete(p.pools, name)
		_ = cached.Close()
	}
	p.mu.Unlock()
	return nil
}

// CreateTable 创建数据表。
func (p *Postgres) CreateTable(ctx context.Context, db, schema string, spec model.CreateTableSpec) error {
	pool, err := p.pool(db)
	if err != nil {
		return err
	}
	sc := p.schemaOf(schema)
	defs := make([]string, 0, len(spec.Columns)+1)
	for _, c := range spec.Columns {
		var b strings.Builder
		b.WriteString(p.QuoteIdent(c.Name))
		b.WriteString(" ")
		b.WriteString(c.Type)
		if c.AutoIncrement {
			b.WriteString(" GENERATED BY DEFAULT AS IDENTITY")
		}
		if !c.Nullable {
			b.WriteString(" NOT NULL")
		}
		if !c.AutoIncrement && c.DefaultValue != nil && *c.DefaultValue != "" {
			b.WriteString(" DEFAULT ")
			b.WriteString(*c.DefaultValue)
		}
		defs = append(defs, b.String())
	}
	pks := []string{}
	for _, c := range spec.Columns {
		if c.Primary {
			pks = append(pks, p.QuoteIdent(c.Name))
		}
	}
	if len(pks) > 0 {
		defs = append(defs, "PRIMARY KEY ("+strings.Join(pks, ", ")+")")
	}
	_, err = pool.ExecContext(ctx, "CREATE TABLE "+p.QuoteIdent(sc)+"."+p.QuoteIdent(spec.Name)+" ("+strings.Join(defs, ", ")+")")
	return err
}

// DropTable 删除数据表。
func (p *Postgres) DropTable(ctx context.Context, db, schema, table string) error {
	pool, err := p.pool(db)
	if err != nil {
		return err
	}
	_, err = pool.ExecContext(ctx, "DROP TABLE "+p.QuoteIdent(p.schemaOf(schema))+"."+p.QuoteIdent(table))
	return err
}

// TruncateTable 清空数据表。
func (p *Postgres) TruncateTable(ctx context.Context, db, schema, table string) error {
	pool, err := p.pool(db)
	if err != nil {
		return err
	}
	_, err = pool.ExecContext(ctx, "TRUNCATE TABLE "+p.QuoteIdent(p.schemaOf(schema))+"."+p.QuoteIdent(table))
	return err
}

// RenameTable 重命名数据表。
func (p *Postgres) RenameTable(ctx context.Context, db, schema, oldName, newName string) error {
	pool, err := p.pool(db)
	if err != nil {
		return err
	}
	_, err = pool.ExecContext(ctx,
		"ALTER TABLE "+p.QuoteIdent(p.schemaOf(schema))+"."+p.QuoteIdent(oldName)+" RENAME TO "+p.QuoteIdent(newName))
	return err
}

// Close 关闭所有连接池。
func (p *Postgres) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var first error
	for name, conn := range p.pools {
		if err := conn.Close(); err != nil && first == nil {
			first = err
		}
		delete(p.pools, name)
	}
	return first
}

func normalizePostgres(v any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case time.Time:
		return val.UTC().Format(time.RFC3339)
	case []byte:
		return hex.EncodeToString(val)
	case string, bool, int64, int32, int16, int, float64, float32:
		return val
	default:
		if data, err := json.Marshal(val); err == nil {
			return string(data)
		}
		return ""
	}
}

// ---- 对象浏览 ----

// ListObjects 列出指定类别的数据库对象。
func (p *Postgres) ListObjects(ctx context.Context, db, schema string, kind model.ObjectKind) ([]model.DbObject, error) {
	pool, err := p.pool(db)
	if err != nil {
		return nil, err
	}
	sc := p.schemaOf(schema)
	out := []model.DbObject{}
	switch kind {
	case model.ObjectTable:
		tables, err := p.ListTables(ctx, db, schema)
		if err != nil {
			return nil, err
		}
		for _, name := range tables {
			out = append(out, model.DbObject{Name: name, Schema: sc, Kind: kind})
		}
		return out, nil
	case model.ObjectView:
		rows, err := pool.QueryContext(ctx,
			"SELECT table_name FROM information_schema.views WHERE table_schema = $1 ORDER BY table_name", sc)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, model.DbObject{Name: name, Schema: sc, Kind: kind})
		}
		return out, rows.Err()
	case model.ObjectProcedure, model.ObjectFunction:
		rows, err := pool.QueryContext(ctx,
			`SELECT routine_name FROM information_schema.routines
			 WHERE routine_schema = $1 AND routine_type = $2 ORDER BY routine_name`,
			sc, strings.ToUpper(string(kind)))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, model.DbObject{Name: name, Schema: sc, Kind: kind})
		}
		return out, rows.Err()
	case model.ObjectTrigger:
		rows, err := pool.QueryContext(ctx,
			`SELECT trigger_name, event_object_table, action_timing, event_manipulation
			 FROM information_schema.triggers WHERE trigger_schema = $1 ORDER BY trigger_name`, sc)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name, table, timing, event string
			if err := rows.Scan(&name, &table, &timing, &event); err != nil {
				return nil, err
			}
			out = append(out, model.DbObject{
				Name:   name,
				Schema: sc,
				Kind:   kind,
				Detail: strings.TrimSpace(timing + " " + event + " ON " + table),
			})
		}
		return out, rows.Err()
	}
	return out, nil
}

// GetObjectDDL 返回对象定义语句。
func (p *Postgres) GetObjectDDL(ctx context.Context, db, schema string, kind model.ObjectKind, name string) (string, error) {
	pool, err := p.pool(db)
	if err != nil {
		return "", err
	}
	sc := p.schemaOf(schema)
	qualified := p.QuoteIdent(sc) + "." + p.QuoteIdent(name)
	switch kind {
	case model.ObjectView:
		var def string
		if err := pool.QueryRowContext(ctx, "SELECT pg_get_viewdef($1::regclass, true)", qualified).Scan(&def); err != nil {
			return "", err
		}
		return "CREATE OR REPLACE VIEW " + qualified + " AS\n" + def, nil
	case model.ObjectFunction, model.ObjectProcedure:
		var def string
		err := pool.QueryRowContext(ctx,
			`SELECT pg_get_functiondef(pr.oid) FROM pg_proc pr
			 JOIN pg_namespace n ON n.oid = pr.pronamespace
			 WHERE n.nspname = $1 AND pr.proname = $2 ORDER BY pr.oid LIMIT 1`, sc, name).Scan(&def)
		if err != nil {
			return "", err
		}
		return def, nil
	case model.ObjectTrigger:
		var def string
		err := pool.QueryRowContext(ctx,
			`SELECT pg_get_triggerdef(t.oid) FROM pg_trigger t
			 JOIN pg_class c ON c.oid = t.tgrelid
			 JOIN pg_namespace n ON n.oid = c.relnamespace
			 WHERE n.nspname = $1 AND t.tgname = $2 AND NOT t.tgisinternal LIMIT 1`, sc, name).Scan(&def)
		if err != nil {
			return "", err
		}
		return def, nil
	}
	return "", fmt.Errorf("不支持查看该对象定义")
}

// DropObject 删除一个数据库对象。
func (p *Postgres) DropObject(ctx context.Context, db, schema string, kind model.ObjectKind, name string) error {
	pool, err := p.pool(db)
	if err != nil {
		return err
	}
	sc := p.schemaOf(schema)
	qualified := p.QuoteIdent(sc) + "." + p.QuoteIdent(name)
	var statement string
	switch kind {
	case model.ObjectView:
		statement = "DROP VIEW " + qualified
	case model.ObjectProcedure:
		statement = "DROP PROCEDURE " + qualified
	case model.ObjectFunction:
		statement = "DROP FUNCTION " + qualified
	case model.ObjectTrigger:
		var table string
		if err := pool.QueryRowContext(ctx,
			`SELECT c.relname FROM pg_trigger t
			 JOIN pg_class c ON c.oid = t.tgrelid
			 JOIN pg_namespace n ON n.oid = c.relnamespace
			 WHERE n.nspname = $1 AND t.tgname = $2 AND NOT t.tgisinternal LIMIT 1`, sc, name).Scan(&table); err != nil {
			return err
		}
		statement = "DROP TRIGGER " + p.QuoteIdent(name) + " ON " + p.QuoteIdent(sc) + "." + p.QuoteIdent(table)
	case model.ObjectTable:
		statement = "DROP TABLE " + qualified
	default:
		return fmt.Errorf("不支持删除该对象")
	}
	_, err = pool.ExecContext(ctx, statement)
	return err
}

// Explain 返回执行计划。
func (p *Postgres) Explain(ctx context.Context, db, schema, statement string) (model.QueryResult, error) {
	return p.Query(ctx, db, schema, "EXPLAIN (FORMAT TEXT) "+strings.TrimSpace(strings.TrimSuffix(statement, ";")), 0)
}

// SearchObjects 按关键字搜索表与列。
func (p *Postgres) SearchObjects(ctx context.Context, db, schema, keyword string) ([]model.DbObject, error) {
	pool, err := p.pool(db)
	if err != nil {
		return nil, err
	}
	sc := p.schemaOf(schema)
	like := "%" + keyword + "%"
	out := []model.DbObject{}
	seen := map[string]bool{}

	rows, err := pool.QueryContext(ctx,
		`SELECT c.relname, c.relkind FROM pg_class c
		 JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = $1 AND c.relkind IN ('r','p','v') AND c.relname ILIKE $2
		 ORDER BY c.relname LIMIT 200`, sc, like)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name, relkind string
		if err := rows.Scan(&name, &relkind); err != nil {
			rows.Close()
			return nil, err
		}
		kind := model.ObjectTable
		if relkind == "v" {
			kind = model.ObjectView
		}
		key := string(kind) + ":" + name + ":"
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, model.DbObject{Name: name, Schema: sc, Kind: kind})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	colRows, err := pool.QueryContext(ctx,
		`SELECT c.relname, a.attname, format_type(a.atttypid, a.atttypmod)
		 FROM pg_attribute a
		 JOIN pg_class c ON c.oid = a.attrelid
		 JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = $1 AND a.attnum > 0 AND NOT a.attisdropped
		   AND c.relkind IN ('r','p','v') AND a.attname ILIKE $2
		 ORDER BY c.relname, a.attnum LIMIT 200`, sc, like)
	if err != nil {
		return nil, err
	}
	defer colRows.Close()
	for colRows.Next() {
		var table, column, colType string
		if err := colRows.Scan(&table, &column, &colType); err != nil {
			return nil, err
		}
		detail := fmt.Sprintf("列 %s · %s", column, colType)
		key := "table:" + table + ":" + detail
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, model.DbObject{Name: table, Schema: sc, Kind: model.ObjectTable, Detail: detail})
	}
	return out, colRows.Err()
}

// Catalog 返回表与列元数据。
func (p *Postgres) Catalog(ctx context.Context, db, schema string) (model.Catalog, error) {
	pool, err := p.pool(db)
	if err != nil {
		return model.Catalog{}, err
	}
	sc := p.schemaOf(schema)
	out := model.Catalog{Tables: []string{}, Columns: map[string][]string{}}
	rows, err := pool.QueryContext(ctx,
		`SELECT table_name, column_name FROM information_schema.columns
		 WHERE table_schema = $1 ORDER BY table_name, ordinal_position`, sc)
	if err != nil {
		return model.Catalog{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return model.Catalog{}, err
		}
		if _, ok := out.Columns[table]; !ok {
			out.Tables = append(out.Tables, table)
		}
		out.Columns[table] = append(out.Columns[table], column)
	}
	return out, rows.Err()
}

// ExecDDL 依次执行 DDL 语句。
func (p *Postgres) ExecDDL(ctx context.Context, db, schema string, statements []string) error {
	pool, err := p.pool(db)
	if err != nil {
		return err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if schema != "" {
		if _, err := conn.ExecContext(ctx, "SET search_path TO "+p.QuoteIdent(schema)+", public"); err != nil {
			return err
		}
	}
	for _, statement := range statements {
		if strings.HasPrefix(strings.TrimSpace(statement), "--") {
			continue
		}
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}