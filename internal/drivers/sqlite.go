package drivers

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ly215684/onedb/internal/model"
)

// SQLite 是 SQLite 驱动，直接读写数据库文件（纯 Go，无 cgo）。
type SQLite struct {
	filePath string

	once sync.Once
	db   *sql.DB
	err  error
}

// NewSQLite 创建一个 SQLite 驱动。
func NewSQLite(filePath string) *SQLite {
	return &SQLite{filePath: filePath}
}

func (s *SQLite) conn() (*sql.DB, error) {
	s.once.Do(func() {
		dsn := ":memory:"
		if s.filePath != "" {
			dsn = "file:" + filepath.ToSlash(s.filePath) + "?_pragma=busy_timeout(5000)"
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			s.err = err
			return
		}
		db.SetMaxOpenConns(1)
		s.db = db
	})
	return s.db, s.err
}

// ServerVersion 返回 SQLite 版本。
func (s *SQLite) ServerVersion(ctx context.Context) (string, error) {
	db, err := s.conn()
	if err != nil {
		return "", err
	}
	var v string
	if err := db.QueryRowContext(ctx, "SELECT sqlite_version()").Scan(&v); err != nil {
		return "", err
	}
	return v, nil
}

// ListDatabases SQLite 只有一个库文件。
func (s *SQLite) ListDatabases(ctx context.Context) ([]string, error) {
	if s.filePath == "" {
		return []string{":memory:"}, nil
	}
	return []string{filepath.Base(s.filePath)}, nil
}

// ListSchemas SQLite 无 schema 层。
func (s *SQLite) ListSchemas(ctx context.Context, db string) ([]string, error) {
	return []string{}, nil
}

// ListTables 返回用户表。
func (s *SQLite) ListTables(ctx context.Context, db, schema string) ([]string, error) {
	conn, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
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
func (s *SQLite) Query(ctx context.Context, db, schema, statement string, limit int) (model.QueryResult, error) {
	conn, err := s.conn()
	if err != nil {
		return model.QueryResult{}, err
	}
	start := time.Now()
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
			row[i] = normalizeSQLite(vals[i])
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
func (s *SQLite) GetTableSchema(ctx context.Context, db, schema, table string) (model.TableSchema, error) {
	conn, err := s.conn()
	if err != nil {
		return model.TableSchema{}, err
	}
	out := model.TableSchema{
		Table:       table,
		Columns:     []model.ColumnDef{},
		Indexes:     []model.IndexDef{},
		ForeignKeys: []model.ForeignKeyDef{},
	}

	colRows, err := conn.QueryContext(ctx, "PRAGMA table_info("+s.QuoteIdent(table)+")")
	if err != nil {
		return model.TableSchema{}, err
	}
	for colRows.Next() {
		var (
			cid        int
			name       string
			colType    string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)
		if err := colRows.Scan(&cid, &name, &colType, &notNull, &defaultVal, &pk); err != nil {
			colRows.Close()
			return model.TableSchema{}, err
		}
		out.Columns = append(out.Columns, model.ColumnDef{
			Name:         name,
			Type:         colType,
			Nullable:     notNull == 0,
			DefaultValue: ptrOrNil(defaultVal),
			IsPrimary:    pk > 0,
		})
	}
	colRows.Close()
	if err := colRows.Err(); err != nil {
		return model.TableSchema{}, err
	}

	idxRows, err := conn.QueryContext(ctx, "PRAGMA index_list("+s.QuoteIdent(table)+")")
	if err != nil {
		return model.TableSchema{}, err
	}
	type rawIndex struct {
		name   string
		unique bool
	}
	rawIndexes := []rawIndex{}
	for idxRows.Next() {
		var (
			seq     int
			name    string
			unique  int
			origin  string
			partial int
		)
		if err := idxRows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			idxRows.Close()
			return model.TableSchema{}, err
		}
		rawIndexes = append(rawIndexes, rawIndex{name: name, unique: unique == 1})
	}
	idxRows.Close()
	if err := idxRows.Err(); err != nil {
		return model.TableSchema{}, err
	}
	for _, idx := range rawIndexes {
		cols := []string{}
		infoRows, err := conn.QueryContext(ctx, "PRAGMA index_info("+s.QuoteIdent(idx.name)+")")
		if err != nil {
			return model.TableSchema{}, err
		}
		for infoRows.Next() {
			var (
				seqno int
				cid   int
				name  sql.NullString
			)
			if err := infoRows.Scan(&seqno, &cid, &name); err != nil {
				infoRows.Close()
				return model.TableSchema{}, err
			}
			if name.Valid {
				cols = append(cols, name.String)
			}
		}
		infoRows.Close()
		out.Indexes = append(out.Indexes, model.IndexDef{Name: idx.name, Columns: cols, Unique: idx.unique, Type: "BTREE"})
	}

	fkRows, err := conn.QueryContext(ctx, "PRAGMA foreign_key_list("+s.QuoteIdent(table)+")")
	if err != nil {
		return model.TableSchema{}, err
	}
	for fkRows.Next() {
		var (
			id       int
			seq      int
			refTable string
			from     string
			to       sql.NullString
			onUpdate string
			onDelete string
			match    string
		)
		if err := fkRows.Scan(&id, &seq, &refTable, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			fkRows.Close()
			return model.TableSchema{}, err
		}
		out.ForeignKeys = append(out.ForeignKeys, model.ForeignKeyDef{
			Name:      fmt.Sprintf("fk_%d", id),
			Column:    from,
			RefTable:  refTable,
			RefColumn: to.String,
			OnDelete:  onDelete,
			OnUpdate:  onUpdate,
		})
	}
	fkRows.Close()
	if err := fkRows.Err(); err != nil {
		return model.TableSchema{}, err
	}
	return out, nil
}

// QuoteIdent 用双引号包裹标识符。
func (s *SQLite) QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// BuildAlterDDL SQLite 仅支持新增列；删除列给出注释提示。
func (s *SQLite) BuildAlterDDL(db, schema string, original, modified model.TableSchema) []string {
	out := []string{}
	t := s.QuoteIdent(modified.Table)
	origMap := map[string]model.ColumnDef{}
	for _, c := range original.Columns {
		origMap[c.Name] = c
	}
	modMap := map[string]model.ColumnDef{}
	for _, c := range modified.Columns {
		modMap[c.Name] = c
	}
	for _, c := range modified.Columns {
		if _, ok := origMap[c.Name]; ok {
			continue
		}
		stmt := "ALTER TABLE " + t + " ADD COLUMN " + c.Name + " " + c.Type
		if !c.Nullable {
			stmt += " NOT NULL"
		}
		if c.DefaultValue != nil && *c.DefaultValue != "" {
			stmt += " DEFAULT " + *c.DefaultValue
		}
		out = append(out, stmt)
	}
	for _, c := range original.Columns {
		if _, ok := modMap[c.Name]; !ok {
			out = append(out, "-- SQLite 不支持 DROP COLUMN，需重建表以删除 "+c.Name)
		}
	}
	return out
}

// BuildDataDML 生成一条数据变更语句。
func (s *SQLite) BuildDataDML(db, schema, table string, kind model.PendingChangeKind, pk map[string]any, column string, value any, row map[string]any) string {
	t := s.QuoteIdent(table)
	where := buildWhere(pk, s.QuoteIdent, "1", "0")
	switch kind {
	case model.ChangeDelete:
		return "DELETE FROM " + t + " WHERE " + where
	case model.ChangeUpdate:
		return "UPDATE " + t + " SET " + s.QuoteIdent(column) + " = " + litSQL(value, "1", "0") + " WHERE " + where
	default:
		return buildInsert(t, row, s.QuoteIdent, "1", "0")
	}
}

// RunBatch 在事务内依次执行语句。
func (s *SQLite) RunBatch(ctx context.Context, db, schema string, statements []string) (int64, error) {
	conn, err := s.conn()
	if err != nil {
		return 0, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, statement := range statements {
		if strings.HasPrefix(strings.TrimSpace(statement), "--") {
			continue
		}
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

// CreateDatabase SQLite 不支持创建数据库。
func (s *SQLite) CreateDatabase(ctx context.Context, name string) error {
	return errors.New("SQLite 不支持创建数据库")
}

// DropDatabase SQLite 不支持删除数据库。
func (s *SQLite) DropDatabase(ctx context.Context, name string) error {
	return errors.New("SQLite 不支持删除数据库")
}

// CreateTable 创建数据表。
func (s *SQLite) CreateTable(ctx context.Context, db, schema string, spec model.CreateTableSpec) error {
	conn, err := s.conn()
	if err != nil {
		return err
	}
	defs := make([]string, 0, len(spec.Columns)+1)
	for _, c := range spec.Columns {
		if c.AutoIncrement {
			defs = append(defs, s.QuoteIdent(c.Name)+" INTEGER PRIMARY KEY AUTOINCREMENT")
			continue
		}
		var b strings.Builder
		b.WriteString(s.QuoteIdent(c.Name))
		b.WriteString(" ")
		b.WriteString(c.Type)
		if !c.Nullable {
			b.WriteString(" NOT NULL")
		}
		if c.DefaultValue != nil && *c.DefaultValue != "" {
			b.WriteString(" DEFAULT ")
			b.WriteString(*c.DefaultValue)
		}
		defs = append(defs, b.String())
	}
	pks := []string{}
	for _, c := range spec.Columns {
		if c.Primary && !c.AutoIncrement {
			pks = append(pks, s.QuoteIdent(c.Name))
		}
	}
	if len(pks) > 0 {
		defs = append(defs, "PRIMARY KEY ("+strings.Join(pks, ", ")+")")
	}
	_, err = conn.ExecContext(ctx, "CREATE TABLE "+s.QuoteIdent(spec.Name)+" ("+strings.Join(defs, ", ")+")")
	return err
}

// DropTable 删除数据表。
func (s *SQLite) DropTable(ctx context.Context, db, schema, table string) error {
	conn, err := s.conn()
	if err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "DROP TABLE "+s.QuoteIdent(table))
	return err
}

// TruncateTable 清空数据表。
func (s *SQLite) TruncateTable(ctx context.Context, db, schema, table string) error {
	conn, err := s.conn()
	if err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "DELETE FROM "+s.QuoteIdent(table))
	return err
}

// RenameTable 重命名数据表。
func (s *SQLite) RenameTable(ctx context.Context, db, schema, oldName, newName string) error {
	conn, err := s.conn()
	if err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "ALTER TABLE "+s.QuoteIdent(oldName)+" RENAME TO "+s.QuoteIdent(newName))
	return err
}

// Close 关闭数据库连接。
func (s *SQLite) Close() error {
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	s.once = sync.Once{}
	return err
}

func normalizeSQLite(v any) any {
	switch val := v.(type) {
	case nil:
		return nil
	case time.Time:
		return val.UTC().Format(time.RFC3339)
	case []byte:
		return hex.EncodeToString(val)
	default:
		return val
	}
}

// ---- 对象浏览 ----

// ListObjects 列出视图与触发器；SQLite 无存储过程与函数。
func (s *SQLite) ListObjects(ctx context.Context, db, schema string, kind model.ObjectKind) ([]model.DbObject, error) {
	conn, err := s.conn()
	if err != nil {
		return nil, err
	}
	out := []model.DbObject{}
	switch kind {
	case model.ObjectTable:
		tables, err := s.ListTables(ctx, db, schema)
		if err != nil {
			return nil, err
		}
		for _, name := range tables {
			out = append(out, model.DbObject{Name: name, Kind: kind})
		}
		return out, nil
	case model.ObjectView, model.ObjectTrigger:
		objectType := "view"
		if kind == model.ObjectTrigger {
			objectType = "trigger"
		}
		rows, err := conn.QueryContext(ctx,
			"SELECT name, tbl_name FROM sqlite_master WHERE type = ? ORDER BY name", objectType)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var name, table string
			if err := rows.Scan(&name, &table); err != nil {
				return nil, err
			}
			detail := ""
			if kind == model.ObjectTrigger {
				detail = "ON " + table
			}
			out = append(out, model.DbObject{Name: name, Kind: kind, Detail: detail})
		}
		return out, rows.Err()
	}
	return out, nil
}

// GetObjectDDL 返回对象定义语句。
func (s *SQLite) GetObjectDDL(ctx context.Context, db, schema string, kind model.ObjectKind, name string) (string, error) {
	conn, err := s.conn()
	if err != nil {
		return "", err
	}
	objectType := ""
	switch kind {
	case model.ObjectView:
		objectType = "view"
	case model.ObjectTrigger:
		objectType = "trigger"
	case model.ObjectTable:
		objectType = "table"
	default:
		return "", fmt.Errorf("SQLite 不支持查看该对象定义")
	}
	var ddl sql.NullString
	err = conn.QueryRowContext(ctx,
		"SELECT sql FROM sqlite_master WHERE type = ? AND name = ?", objectType, name).Scan(&ddl)
	if err != nil {
		return "", err
	}
	return ddl.String, nil
}

// DropObject 删除一个数据库对象。
func (s *SQLite) DropObject(ctx context.Context, db, schema string, kind model.ObjectKind, name string) error {
	conn, err := s.conn()
	if err != nil {
		return err
	}
	var statement string
	switch kind {
	case model.ObjectView:
		statement = "DROP VIEW " + s.QuoteIdent(name)
	case model.ObjectTrigger:
		statement = "DROP TRIGGER " + s.QuoteIdent(name)
	case model.ObjectTable:
		statement = "DROP TABLE " + s.QuoteIdent(name)
	default:
		return fmt.Errorf("SQLite 不支持删除该对象")
	}
	_, err = conn.ExecContext(ctx, statement)
	return err
}

// Explain 返回查询计划。
func (s *SQLite) Explain(ctx context.Context, db, schema, statement string) (model.QueryResult, error) {
	return s.Query(ctx, db, schema, "EXPLAIN QUERY PLAN "+strings.TrimSpace(strings.TrimSuffix(statement, ";")), 0)
}

// SearchObjects 按关键字搜索表与列。
func (s *SQLite) SearchObjects(ctx context.Context, db, schema, keyword string) ([]model.DbObject, error) {
	conn, err := s.conn()
	if err != nil {
		return nil, err
	}
	like := "%" + keyword + "%"
	out := []model.DbObject{}
	seen := map[string]bool{}

	rows, err := conn.QueryContext(ctx,
		`SELECT name, type FROM sqlite_master
		 WHERE type IN ('table','view','trigger') AND name NOT LIKE 'sqlite_%' AND name LIKE ?
		 ORDER BY name LIMIT 200`, like)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name, objectType string
		if err := rows.Scan(&name, &objectType); err != nil {
			rows.Close()
			return nil, err
		}
		kind := model.ObjectTable
		switch objectType {
		case "view":
			kind = model.ObjectView
		case "trigger":
			kind = model.ObjectTrigger
		}
		key := string(kind) + ":" + name + ":"
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, model.DbObject{Name: name, Kind: kind})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	tables, err := s.ListTables(ctx, db, schema)
	if err != nil {
		return nil, err
	}
	for _, table := range tables {
		infoRows, err := conn.QueryContext(ctx, "PRAGMA table_info("+s.QuoteIdent(table)+")")
		if err != nil {
			return nil, err
		}
		for infoRows.Next() {
			var (
				cid, notNull, pk int
				name, colType    string
				defaultVal       sql.NullString
			)
			if err := infoRows.Scan(&cid, &name, &colType, &notNull, &defaultVal, &pk); err != nil {
				infoRows.Close()
				return nil, err
			}
			if !strings.Contains(strings.ToLower(name), strings.ToLower(keyword)) {
				continue
			}
			detail := fmt.Sprintf("列 %s · %s", name, colType)
			key := "table:" + table + ":" + detail
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, model.DbObject{Name: table, Kind: model.ObjectTable, Detail: detail})
		}
		infoRows.Close()
	}
	return out, nil
}

// Catalog 返回表与列元数据。
func (s *SQLite) Catalog(ctx context.Context, db, schema string) (model.Catalog, error) {
	conn, err := s.conn()
	if err != nil {
		return model.Catalog{}, err
	}
	out := model.Catalog{Tables: []string{}, Columns: map[string][]string{}}
	rows, err := conn.QueryContext(ctx,
		`SELECT name FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return model.Catalog{}, err
	}
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return model.Catalog{}, err
		}
		names = append(names, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return model.Catalog{}, err
	}
	for _, name := range names {
		out.Tables = append(out.Tables, name)
		infoRows, err := conn.QueryContext(ctx, "PRAGMA table_info("+s.QuoteIdent(name)+")")
		if err != nil {
			return model.Catalog{}, err
		}
		for infoRows.Next() {
			var (
				cid, notNull, pk int
				column, colType  string
				defaultVal       sql.NullString
			)
			if err := infoRows.Scan(&cid, &column, &colType, &notNull, &defaultVal, &pk); err != nil {
				infoRows.Close()
				return model.Catalog{}, err
			}
			out.Columns[name] = append(out.Columns[name], column)
		}
		infoRows.Close()
	}
	return out, nil
}

// ExecDDL 依次执行 DDL 语句。
func (s *SQLite) ExecDDL(ctx context.Context, db, schema string, statements []string) error {
	conn, err := s.conn()
	if err != nil {
		return err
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