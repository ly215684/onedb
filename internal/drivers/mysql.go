package drivers

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/ly215684/onedb/internal/model"
)

// MySQL 是 MySQL / MariaDB 驱动，按数据库缓存连接池，避免 USE 在连接池上串库。
type MySQL struct {
	host     string
	port     int
	user     string
	password string
	ssl      bool

	mu   sync.Mutex
	pools map[string]*sql.DB
}

// NewMySQL 创建一个 MySQL 驱动。
func NewMySQL(host string, port int, user, password string, ssl bool) *MySQL {
	return &MySQL{host: host, port: port, user: user, password: password, ssl: ssl, pools: map[string]*sql.DB{}}
}

func (m *MySQL) dsn(db string) string {
	cfg := mysql.NewConfig()
	cfg.User = m.user
	cfg.Passwd = m.password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(m.host, strconv.Itoa(m.port))
	cfg.DBName = db
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.MultiStatements = false
	if m.ssl {
		cfg.TLSConfig = "skip-verify"
	}
	return cfg.FormatDSN()
}

func (m *MySQL) pool(db string) (*sql.DB, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.pools[db]; ok {
		return p, nil
	}
	p, err := sql.Open("mysql", m.dsn(db))
	if err != nil {
		return nil, err
	}
	p.SetMaxOpenConns(5)
	p.SetConnMaxLifetime(time.Hour)
	m.pools[db] = p
	return p, nil
}

// ServerVersion 返回服务端版本号。
func (m *MySQL) ServerVersion(ctx context.Context) (string, error) {
	p, err := m.pool("")
	if err != nil {
		return "", err
	}
	var v string
	if err := p.QueryRowContext(ctx, "SELECT VERSION()").Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

// ListDatabases 返回所有数据库。
func (m *MySQL) ListDatabases(ctx context.Context) ([]string, error) {
	p, err := m.pool("")
	if err != nil {
		return nil, err
	}
	rows, err := p.QueryContext(ctx, "SHOW DATABASES")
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

// ListSchemas MySQL 无独立 schema 层。
func (m *MySQL) ListSchemas(ctx context.Context, db string) ([]string, error) {
	return []string{}, nil
}

// ListTables 返回指定库的基表。
func (m *MySQL) ListTables(ctx context.Context, db, schema string) ([]string, error) {
	p, err := m.pool("")
	if err != nil {
		return nil, err
	}
	rows, err := p.QueryContext(ctx,
		"SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_TYPE = 'BASE TABLE' ORDER BY TABLE_NAME", db)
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
func (m *MySQL) Query(ctx context.Context, db, schema, statement string, limit int) (model.QueryResult, error) {
	start := time.Now()
	p, err := m.pool(db)
	if err != nil {
		return model.QueryResult{}, err
	}
	final := applyLimit(statement, limit)
	if !returnsRows(final) {
		res, err := p.ExecContext(ctx, final)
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
	rows, err := p.QueryContext(ctx, final)
	if err != nil {
		return model.QueryResult{}, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return model.QueryResult{}, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return model.QueryResult{}, err
	}
	result := model.QueryResult{Columns: cols, Rows: [][]any{}, DurationMs: 0}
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
			row[i] = normalizeMySQL(vals[i], types[i].DatabaseTypeName())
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
func (m *MySQL) GetTableSchema(ctx context.Context, db, schema, table string) (model.TableSchema, error) {
	p, err := m.pool(db)
	if err != nil {
		return model.TableSchema{}, err
	}

	out := model.TableSchema{
		Table:       table,
		Columns:     []model.ColumnDef{},
		Indexes:     []model.IndexDef{},
		ForeignKeys: []model.ForeignKeyDef{},
	}

	cols, err := p.QueryContext(ctx,
		`SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_DEFAULT, COLUMN_KEY, EXTRA, COLUMN_COMMENT
		 FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, db, table)
	if err != nil {
		return model.TableSchema{}, err
	}
	for cols.Next() {
		var (
			name, colType, isNullable, extra string
			colDefault                       sql.NullString
			colKey                           string
			comment                          sql.NullString
		)
		if err := cols.Scan(&name, &colType, &isNullable, &colDefault, &colKey, &extra, &comment); err != nil {
			cols.Close()
			return model.TableSchema{}, err
		}
		col := model.ColumnDef{
			Name:            name,
			Type:            colType,
			Nullable:        isNullable == "YES",
			DefaultValue:    nil,
			Comment:         comment.String,
			IsPrimary:       colKey == "PRI",
			IsUnique:        colKey == "UNI",
			IsAutoIncrement: strings.Contains(extra, "auto_increment"),
		}
		if colDefault.Valid {
			v := colDefault.String
			col.DefaultValue = &v
		}
		out.Columns = append(out.Columns, col)
	}
	cols.Close()
	if err := cols.Err(); err != nil {
		return model.TableSchema{}, err
	}

	idxRows, err := p.QueryContext(ctx,
		`SELECT INDEX_NAME, COLUMN_NAME, NON_UNIQUE, INDEX_TYPE FROM information_schema.STATISTICS
		 WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY INDEX_NAME, SEQ_IN_INDEX`, db, table)
	if err != nil {
		return model.TableSchema{}, err
	}
	idxMap := map[string]*model.IndexDef{}
	order := []string{}
	for idxRows.Next() {
		var name, column, indexType string
		var nonUnique int
		if err := idxRows.Scan(&name, &column, &nonUnique, &indexType); err != nil {
			idxRows.Close()
			return model.TableSchema{}, err
		}
		item, ok := idxMap[name]
		if !ok {
			item = &model.IndexDef{Name: name, Columns: []string{}, Unique: nonUnique == 0, Type: indexType}
			idxMap[name] = item
			order = append(order, name)
		}
		item.Columns = append(item.Columns, column)
	}
	idxRows.Close()
	if err := idxRows.Err(); err != nil {
		return model.TableSchema{}, err
	}
	for _, name := range order {
		out.Indexes = append(out.Indexes, *idxMap[name])
	}

	fkRows, err := p.QueryContext(ctx,
		`SELECT k.CONSTRAINT_NAME, k.COLUMN_NAME, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME, r.DELETE_RULE, r.UPDATE_RULE
		 FROM information_schema.KEY_COLUMN_USAGE k
		 JOIN information_schema.REFERENTIAL_CONSTRAINTS r
		   ON k.CONSTRAINT_NAME = r.CONSTRAINT_NAME AND k.CONSTRAINT_SCHEMA = r.CONSTRAINT_SCHEMA
		 WHERE k.TABLE_SCHEMA = ? AND k.TABLE_NAME = ? AND k.REFERENCED_TABLE_NAME IS NOT NULL`, db, table)
	if err != nil {
		return model.TableSchema{}, err
	}
	for fkRows.Next() {
		var name, column, refTable, refColumn, deleteRule, updateRule string
		if err := fkRows.Scan(&name, &column, &refTable, &refColumn, &deleteRule, &updateRule); err != nil {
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

	var engine, collation, tableComment sql.NullString
	var tableRows sql.NullInt64
	err = p.QueryRowContext(ctx,
		`SELECT ENGINE, TABLE_COLLATION, TABLE_COMMENT, TABLE_ROWS FROM information_schema.TABLES
		 WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?`, db, table).Scan(&engine, &collation, &tableComment, &tableRows)
	if err != nil && err != sql.ErrNoRows {
		return model.TableSchema{}, err
	}
	out.Engine = engine.String
	out.Comment = tableComment.String
	if collation.Valid && collation.String != "" {
		out.Charset = strings.SplitN(collation.String, "_", 2)[0]
	}
	if tableRows.Valid {
		v := tableRows.Int64
		out.RowCount = &v
	}
	return out, nil
}

// QuoteIdent 用反引号包裹标识符。
func (m *MySQL) QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func (m *MySQL) columnDDL(c model.ColumnDef) string {
	var b strings.Builder
	b.WriteString(m.QuoteIdent(c.Name))
	b.WriteString(" ")
	b.WriteString(c.Type)
	if c.Nullable {
		b.WriteString(" NULL")
	} else {
		b.WriteString(" NOT NULL")
	}
	if c.IsAutoIncrement {
		b.WriteString(" AUTO_INCREMENT")
	} else if c.DefaultValue != nil && *c.DefaultValue != "" {
		b.WriteString(" DEFAULT ")
		b.WriteString(litSQL(*c.DefaultValue, "1", "0"))
	}
	if c.Comment != "" {
		b.WriteString(" COMMENT ")
		b.WriteString(litSQL(c.Comment, "1", "0"))
	}
	return b.String()
}

// BuildAlterDDL 生成结构变更语句。
func (m *MySQL) BuildAlterDDL(db, schema string, original, modified model.TableSchema) []string {
	out := []string{}
	t := m.QuoteIdent(db) + "." + m.QuoteIdent(modified.Table)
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
			out = append(out, "ALTER TABLE "+t+" ADD COLUMN "+m.columnDDL(c))
		}
	}
	for _, c := range original.Columns {
		if _, ok := modMap[c.Name]; !ok {
			out = append(out, "ALTER TABLE "+t+" DROP COLUMN "+m.QuoteIdent(c.Name))
		}
	}
	for _, c := range modified.Columns {
		if o, ok := origMap[c.Name]; ok && !reflect.DeepEqual(o, c) {
			out = append(out, "ALTER TABLE "+t+" MODIFY COLUMN "+m.columnDDL(c))
		}
	}
	return out
}

// BuildDataDML 生成一条数据变更语句。
func (m *MySQL) BuildDataDML(db, schema, table string, kind model.PendingChangeKind, pk map[string]any, column string, value any, row map[string]any) string {
	t := m.QuoteIdent(db) + "." + m.QuoteIdent(table)
	where := buildWhere(pk, m.QuoteIdent, "1", "0")
	switch kind {
	case model.ChangeDelete:
		return "DELETE FROM " + t + " WHERE " + where + " LIMIT 1"
	case model.ChangeUpdate:
		return "UPDATE " + t + " SET " + m.QuoteIdent(column) + " = " + litSQL(value, "1", "0") + " WHERE " + where + " LIMIT 1"
	default:
		return buildInsert(t, row, m.QuoteIdent, "1", "0")
	}
}

// RunBatch 在事务内依次执行语句。
func (m *MySQL) RunBatch(ctx context.Context, db, schema string, statements []string) (int64, error) {
	p, err := m.pool(db)
	if err != nil {
		return 0, err
	}
	tx, err := p.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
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
func (m *MySQL) CreateDatabase(ctx context.Context, name string) error {
	p, err := m.pool("")
	if err != nil {
		return err
	}
	_, err = p.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS "+m.QuoteIdent(name))
	return err
}

// DropDatabase 删除数据库。
func (m *MySQL) DropDatabase(ctx context.Context, name string) error {
	p, err := m.pool("")
	if err != nil {
		return err
	}
	if _, err := p.ExecContext(ctx, "DROP DATABASE IF EXISTS "+m.QuoteIdent(name)); err != nil {
		return err
	}
	m.mu.Lock()
	if cached, ok := m.pools[name]; ok {
		delete(m.pools, name)
		_ = cached.Close()
	}
	m.mu.Unlock()
	return nil
}

// CreateTable 创建数据表。
func (m *MySQL) CreateTable(ctx context.Context, db, schema string, spec model.CreateTableSpec) error {
	p, err := m.pool(db)
	if err != nil {
		return err
	}
	defs := make([]string, 0, len(spec.Columns)+1)
	for _, c := range spec.Columns {
		var b strings.Builder
		b.WriteString(m.QuoteIdent(c.Name))
		b.WriteString(" ")
		b.WriteString(c.Type)
		if c.Nullable {
			b.WriteString(" NULL")
		} else {
			b.WriteString(" NOT NULL")
		}
		if c.AutoIncrement {
			b.WriteString(" AUTO_INCREMENT")
		} else if c.DefaultValue != nil && *c.DefaultValue != "" {
			b.WriteString(" DEFAULT ")
			b.WriteString(*c.DefaultValue)
		}
		defs = append(defs, b.String())
	}
	pks := []string{}
	for _, c := range spec.Columns {
		if c.Primary {
			pks = append(pks, m.QuoteIdent(c.Name))
		}
	}
	if len(pks) > 0 {
		defs = append(defs, "PRIMARY KEY ("+strings.Join(pks, ", ")+")")
	}
	_, err = p.ExecContext(ctx, "CREATE TABLE "+m.QuoteIdent(db)+"."+m.QuoteIdent(spec.Name)+" ("+strings.Join(defs, ", ")+")")
	return err
}

// DropTable 删除数据表。
func (m *MySQL) DropTable(ctx context.Context, db, schema, table string) error {
	p, err := m.pool(db)
	if err != nil {
		return err
	}
	_, err = p.ExecContext(ctx, "DROP TABLE "+m.QuoteIdent(db)+"."+m.QuoteIdent(table))
	return err
}

// TruncateTable 清空数据表。
func (m *MySQL) TruncateTable(ctx context.Context, db, schema, table string) error {
	p, err := m.pool(db)
	if err != nil {
		return err
	}
	_, err = p.ExecContext(ctx, "TRUNCATE TABLE "+m.QuoteIdent(db)+"."+m.QuoteIdent(table))
	return err
}

// RenameTable 重命名数据表。
func (m *MySQL) RenameTable(ctx context.Context, db, schema, oldName, newName string) error {
	p, err := m.pool(db)
	if err != nil {
		return err
	}
	_, err = p.ExecContext(ctx,
		"RENAME TABLE "+m.QuoteIdent(db)+"."+m.QuoteIdent(oldName)+" TO "+m.QuoteIdent(db)+"."+m.QuoteIdent(newName))
	return err
}

// Close 关闭所有连接池。
func (m *MySQL) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var first error
	for name, p := range m.pools {
		if err := p.Close(); err != nil && first == nil {
			first = err
		}
		delete(m.pools, name)
	}
	return first
}

func buildWhere(pk map[string]any, quote func(string) string, trueLit, falseLit string) string {
	parts := make([]string, 0, len(pk))
	for k, v := range pk {
		parts = append(parts, quote(k)+" = "+litSQL(v, trueLit, falseLit))
	}
	return strings.Join(parts, " AND ")
}

func buildInsert(table string, row map[string]any, quote func(string) string, trueLit, falseLit string) string {
	cols := make([]string, 0, len(row))
	vals := make([]string, 0, len(row))
	for k, v := range row {
		cols = append(cols, quote(k))
		vals = append(vals, litSQL(v, trueLit, falseLit))
	}
	return "INSERT INTO " + table + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(vals, ", ") + ")"
}

var mysqlIntTypes = map[string]bool{
	"TINYINT": true, "SMALLINT": true, "MEDIUMINT": true, "INT": true, "INTEGER": true,
	"BIGINT": true, "YEAR": true, "UNSIGNED TINYINT": true, "UNSIGNED SMALLINT": true,
	"UNSIGNED MEDIUMINT": true, "UNSIGNED INT": true, "UNSIGNED BIGINT": true,
}

var mysqlFloatTypes = map[string]bool{
	"DECIMAL": true, "NUMERIC": true, "FLOAT": true, "DOUBLE": true, "REAL": true,
	"UNSIGNED DECIMAL": true, "UNSIGNED FLOAT": true, "UNSIGNED DOUBLE": true,
}

func normalizeMySQL(v any, dbType string) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case time.Time:
		return val.UTC().Format(time.RFC3339)
	case []byte:
		up := strings.ToUpper(dbType)
		if strings.Contains(up, "BLOB") || strings.Contains(up, "BINARY") || up == "GEOMETRY" {
			return hex.EncodeToString(val)
		}
		s := string(val)
		if mysqlIntTypes[up] {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				return n
			}
		}
		if mysqlFloatTypes[up] {
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				return f
			}
		}
		return s
	case int64, float64, bool:
		return val
	case string:
		return val
	default:
		return fmt.Sprintf("%v", val)
	}
}

// ---- 对象浏览 ----

// ListObjects 列出指定类别的数据库对象。
func (m *MySQL) ListObjects(ctx context.Context, db, schema string, kind model.ObjectKind) ([]model.DbObject, error) {
	p, err := m.pool("")
	if err != nil {
		return nil, err
	}
	out := []model.DbObject{}
	switch kind {
	case model.ObjectTable:
		tables, err := m.ListTables(ctx, db, schema)
		if err != nil {
			return nil, err
		}
		for _, name := range tables {
			out = append(out, model.DbObject{Name: name, Schema: db, Kind: kind})
		}
		return out, nil
	case model.ObjectView:
		rows, err := p.QueryContext(ctx,
			"SELECT TABLE_NAME FROM information_schema.VIEWS WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME", db)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, model.DbObject{Name: name, Schema: db, Kind: kind})
		}
		return out, rows.Err()
	case model.ObjectProcedure, model.ObjectFunction:
		rows, err := p.QueryContext(ctx,
			`SELECT ROUTINE_NAME FROM information_schema.ROUTINES
			 WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE = ? ORDER BY ROUTINE_NAME`,
			db, strings.ToUpper(string(kind)))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, model.DbObject{Name: name, Schema: db, Kind: kind})
		}
		return out, rows.Err()
	case model.ObjectTrigger:
		rows, err := p.QueryContext(ctx,
			`SELECT TRIGGER_NAME, EVENT_OBJECT_TABLE, ACTION_TIMING, EVENT_MANIPULATION
			 FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = ? ORDER BY TRIGGER_NAME`, db)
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
				Schema: db,
				Kind:   kind,
				Detail: fmt.Sprintf("%s %s ON %s", timing, event, table),
			})
		}
		return out, rows.Err()
	}
	return out, nil
}

// GetObjectDDL 返回对象定义语句。
func (m *MySQL) GetObjectDDL(ctx context.Context, db, schema string, kind model.ObjectKind, name string) (string, error) {
	qualified := m.QuoteIdent(db) + "." + m.QuoteIdent(name)
	var statement, ddlColumn string
	switch kind {
	case model.ObjectView:
		statement, ddlColumn = "SHOW CREATE VIEW "+qualified, "Create View"
	case model.ObjectProcedure:
		statement, ddlColumn = "SHOW CREATE PROCEDURE "+qualified, "Create Procedure"
	case model.ObjectFunction:
		statement, ddlColumn = "SHOW CREATE FUNCTION "+qualified, "Create Function"
	case model.ObjectTrigger:
		statement, ddlColumn = "SHOW CREATE TRIGGER "+qualified, "SQL Original Statement"
	default:
		return "", fmt.Errorf("不支持查看该对象定义")
	}
	return m.showCreate(ctx, statement, ddlColumn)
}

func (m *MySQL) showCreate(ctx context.Context, statement, ddlColumn string) (string, error) {
	p, err := m.pool("")
	if err != nil {
		return "", err
	}
	rows, err := p.QueryContext(ctx, statement)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	if !rows.Next() {
		return "", fmt.Errorf("对象不存在")
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return "", err
	}
	for i, c := range cols {
		if strings.EqualFold(c, ddlColumn) {
			return valueString(vals[i]), nil
		}
	}
	if len(vals) > 1 {
		return valueString(vals[1]), nil
	}
	return "", fmt.Errorf("无法读取对象定义")
}

// DropObject 删除一个数据库对象。
func (m *MySQL) DropObject(ctx context.Context, db, schema string, kind model.ObjectKind, name string) error {
	p, err := m.pool("")
	if err != nil {
		return err
	}
	qualified := m.QuoteIdent(db) + "." + m.QuoteIdent(name)
	var statement string
	switch kind {
	case model.ObjectView:
		statement = "DROP VIEW " + qualified
	case model.ObjectProcedure:
		statement = "DROP PROCEDURE " + qualified
	case model.ObjectFunction:
		statement = "DROP FUNCTION " + qualified
	case model.ObjectTrigger:
		statement = "DROP TRIGGER " + qualified
	case model.ObjectTable:
		statement = "DROP TABLE " + qualified
	default:
		return fmt.Errorf("不支持删除该对象")
	}
	_, err = p.ExecContext(ctx, statement)
	return err
}

// Explain 返回执行计划。
func (m *MySQL) Explain(ctx context.Context, db, schema, statement string) (model.QueryResult, error) {
	return m.Query(ctx, db, schema, "EXPLAIN "+strings.TrimSpace(strings.TrimSuffix(statement, ";")), 0)
}

// SearchObjects 按关键字搜索表与列。
func (m *MySQL) SearchObjects(ctx context.Context, db, schema, keyword string) ([]model.DbObject, error) {
	p, err := m.pool("")
	if err != nil {
		return nil, err
	}
	like := "%" + keyword + "%"
	out := []model.DbObject{}
	seen := map[string]bool{}

	rows, err := p.QueryContext(ctx,
		`SELECT TABLE_NAME, TABLE_TYPE FROM information_schema.TABLES
		 WHERE TABLE_SCHEMA = ? AND TABLE_NAME LIKE ? ORDER BY TABLE_NAME LIMIT 200`, db, like)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name, tableType string
		if err := rows.Scan(&name, &tableType); err != nil {
			rows.Close()
			return nil, err
		}
		kind := model.ObjectTable
		if tableType == "VIEW" {
			kind = model.ObjectView
		}
		key := string(kind) + ":" + name + ":"
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, model.DbObject{Name: name, Schema: db, Kind: kind})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	colRows, err := p.QueryContext(ctx,
		`SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE FROM information_schema.COLUMNS
		 WHERE TABLE_SCHEMA = ? AND COLUMN_NAME LIKE ? ORDER BY TABLE_NAME, ORDINAL_POSITION LIMIT 200`, db, like)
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
		out = append(out, model.DbObject{Name: table, Schema: db, Kind: model.ObjectTable, Detail: detail})
	}
	return out, colRows.Err()
}

// Catalog 返回表与列元数据。
func (m *MySQL) Catalog(ctx context.Context, db, schema string) (model.Catalog, error) {
	p, err := m.pool("")
	if err != nil {
		return model.Catalog{}, err
	}
	out := model.Catalog{Tables: []string{}, Columns: map[string][]string{}}
	rows, err := p.QueryContext(ctx,
		`SELECT TABLE_NAME, COLUMN_NAME FROM information_schema.COLUMNS
		 WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME, ORDINAL_POSITION`, db)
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
func (m *MySQL) ExecDDL(ctx context.Context, db, schema string, statements []string) error {
	p, err := m.pool(db)
	if err != nil {
		return err
	}
	for _, statement := range statements {
		if strings.HasPrefix(strings.TrimSpace(statement), "--") {
			continue
		}
		if _, err := p.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// valueString 把驱动返回的值转成字符串。
func valueString(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(val)
	case string:
		return val
	default:
		return fmt.Sprintf("%v", val)
	}
}