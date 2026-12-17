// Package drivers 实现各数据库的访问逻辑。
package drivers

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ly215684/onedb/internal/model"
)

// RelationalDriver 是关系型数据库的统一驱动接口（MySQL / PostgreSQL / SQLite）。
type RelationalDriver interface {
	ServerVersion(ctx context.Context) (string, error)
	ListDatabases(ctx context.Context) ([]string, error)
	ListSchemas(ctx context.Context, db string) ([]string, error)
	ListTables(ctx context.Context, db, schema string) ([]string, error)
	Query(ctx context.Context, db, schema, statement string, limit int) (model.QueryResult, error)
	GetTableSchema(ctx context.Context, db, schema, table string) (model.TableSchema, error)
	// BuildAlterDDL 生成把 original 改成 modified 所需的 DDL 语句列表。
	BuildAlterDDL(db, schema string, original, modified model.TableSchema) []string
	// BuildDataDML 根据主键定位行，生成 UPDATE/INSERT/DELETE 语句。
	BuildDataDML(db, schema, table string, kind model.PendingChangeKind, pk map[string]any, column string, value any, row map[string]any) string
	// RunBatch 在同一事务内依次执行 DML 语句，返回受影响行数总和。
	RunBatch(ctx context.Context, db, schema string, statements []string) (int64, error)

	// ListObjects 列出指定类别的数据库对象。
	ListObjects(ctx context.Context, db, schema string, kind model.ObjectKind) ([]model.DbObject, error)
	// GetObjectDDL 返回对象定义语句。
	GetObjectDDL(ctx context.Context, db, schema string, kind model.ObjectKind, name string) (string, error)
	// DropObject 删除一个数据库对象。
	DropObject(ctx context.Context, db, schema string, kind model.ObjectKind, name string) error
	// Explain 返回执行计划结果。
	Explain(ctx context.Context, db, schema, statement string) (model.QueryResult, error)
	// SearchObjects 按关键字搜索表与列。
	SearchObjects(ctx context.Context, db, schema, keyword string) ([]model.DbObject, error)
	// Catalog 返回表与列元数据，用于编辑补全。
	Catalog(ctx context.Context, db, schema string) (model.Catalog, error)
	// ExecDDL 依次执行 DDL 语句（DDL 不开启事务）。
	ExecDDL(ctx context.Context, db, schema string, statements []string) error

	CreateDatabase(ctx context.Context, name string) error
	DropDatabase(ctx context.Context, name string) error
	CreateTable(ctx context.Context, db, schema string, spec model.CreateTableSpec) error
	DropTable(ctx context.Context, db, schema, table string) error
	TruncateTable(ctx context.Context, db, schema, table string) error
	RenameTable(ctx context.Context, db, schema, oldName, newName string) error
	QuoteIdent(name string) string
	Close() error
}

var limitRe = regexp.MustCompile(`(?i)limit\s+\d+`)

// applyLimit 只对无 LIMIT 的 SELECT 追加行数限制，保持与旧版本一致。
func applyLimit(statement string, limit int) string {
	if limit <= 0 {
		return statement
	}
	if !startsWithKeyword(statement, "select") {
		return statement
	}
	if limitRe.MatchString(statement) {
		return statement
	}
	return strings.TrimRight(strings.TrimSpace(statement), ";") + " LIMIT " + strconv.Itoa(limit)
}

// returnsRows 判断语句是否返回结果集，用于区分 Query 与 Exec。
func returnsRows(statement string) bool {
	for _, kw := range []string{"select", "show", "describe", "desc", "explain", "with", "values", "table", "pragma"} {
		if startsWithKeyword(statement, kw) {
			return true
		}
	}
	return false
}

// startsWithKeyword 忽略前导空白与注释，判断语句首个关键字。
func startsWithKeyword(statement, keyword string) bool {
	s := strings.TrimLeft(statement, " \t\r\n")
	for strings.HasPrefix(s, "--") || strings.HasPrefix(s, "/*") {
		if strings.HasPrefix(s, "--") {
			idx := strings.IndexByte(s, '\n')
			if idx < 0 {
				return false
			}
			s = strings.TrimLeft(s[idx+1:], " \t\r\n")
			continue
		}
		idx := strings.Index(s, "*/")
		if idx < 0 {
			return false
		}
		s = strings.TrimLeft(s[idx+2:], " \t\r\n")
	}
	if len(s) < len(keyword) {
		return false
	}
	if !strings.EqualFold(s[:len(keyword)], keyword) {
		return false
	}
	rest := s[len(keyword):]
	return rest == "" || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\n' || rest[0] == '\r' || rest[0] == '('
}

// litSQL 把 Go 值渲染成 SQL 字面量。
func litSQL(v any, booleanTrue, booleanFalse string) string {
	switch val := v.(type) {
	case nil:
		return "NULL"
	case bool:
		if val {
			return booleanTrue
		}
		return booleanFalse
	case int:
		return strconv.Itoa(val)
	case int8, int16, int32, int64:
		return fmt.Sprintf("%d", val)
	case uint, uint8, uint16, uint32, uint64:
		return fmt.Sprintf("%d", val)
	case float32:
		return strconv.FormatFloat(float64(val), 'f', -1, 32)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case jsonNumber:
		return string(val)
	default:
		return "'" + strings.ReplaceAll(fmt.Sprintf("%v", val), "'", "''") + "'"
	}
}

// jsonNumber 兼容 json.Number，避免引入额外的类型判断。
type jsonNumber string

// stringPtrDeref 返回指针指向的字符串，nil 返回空串。
func stringPtrDeref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// ptrString 把字符串转成指针，空串返回 nil。
func ptrString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}