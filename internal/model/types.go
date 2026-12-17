// Package model 定义跨层共享的 DTO 与枚举，json tag 与前端契约保持一致。
package model

// DbType 数据库类型。
type DbType string

const (
	TypeMySQL    DbType = "mysql"
	TypePostgres DbType = "postgres"
	TypeMongo    DbType = "mongo"
	TypeMongoSRV DbType = "mongo-srv"
	TypeSQLite   DbType = "sqlite"
	TypeRedis    DbType = "redis"
)

// SSHAuthType SSH 认证方式。
type SSHAuthType string

const (
	SSHAuthPassword   SSHAuthType = "password"
	SSHAuthPrivateKey SSHAuthType = "privateKey"
)

// ThemeMode 主题模式。
type ThemeMode string

const (
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
	ThemeSystem ThemeMode = "system"
)

// Density 界面密度。
type Density string

const (
	DensityCompact Density = "compact"
	DensityComfy   Density = "comfy"
	DensityLarge   Density = "large"
)

// ThemeStyle 界面配色风格。
type ThemeStyle string

const (
	StyleCool     ThemeStyle = "cool"
	StyleWarm     ThemeStyle = "warm"
	StyleContrast ThemeStyle = "contrast"
)

// Language 界面语言。
type Language string

const (
	LanguageZH Language = "zh"
	LanguageEN Language = "en"
)

// UpdateStatus 自动更新状态。
type UpdateStatus string

const (
	UpdateIdle         UpdateStatus = "idle"
	UpdateChecking     UpdateStatus = "checking"
	UpdateAvailable    UpdateStatus = "available"
	UpdateNotAvailable UpdateStatus = "not-available"
	UpdateDownloading  UpdateStatus = "downloading"
	UpdateDownloaded   UpdateStatus = "downloaded"
	UpdateError        UpdateStatus = "error"
)

// PendingChangeKind 数据网格待提交变更的类型。
type PendingChangeKind string

const (
	ChangeUpdate PendingChangeKind = "update"
	ChangeInsert PendingChangeKind = "insert"
	ChangeDelete PendingChangeKind = "delete"
)

// SSHTunnel SSH 跳板配置。
type SSHTunnel struct {
	Enabled    bool        `json:"enabled"`
	Host       string      `json:"host"`
	Port       int         `json:"port"`
	Username   string      `json:"username"`
	AuthType   SSHAuthType `json:"authType"`
	Password   string      `json:"password,omitempty"`
	PrivateKey string      `json:"privateKey,omitempty"`
	Passphrase string      `json:"passphrase,omitempty"`
}

// ConnectionConfig 一条数据库连接配置。
type ConnectionConfig struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Type      DbType     `json:"type"`
	Color     string     `json:"color,omitempty"`
	Host      string     `json:"host,omitempty"`
	Port      int        `json:"port,omitempty"`
	User      string     `json:"user,omitempty"`
	Password  string     `json:"password,omitempty"`
	Database  string     `json:"database,omitempty"`
	SrvURL    string     `json:"srvUrl,omitempty"`
	SSL       bool       `json:"ssl,omitempty"`
	SSH       *SSHTunnel `json:"ssh,omitempty"`
	CreatedAt int64      `json:"createdAt"`
}

// TestResult 连接测试结果。
type TestResult struct {
	OK            bool   `json:"ok"`
	Message       string `json:"message"`
	LatencyMs     int64  `json:"latencyMs,omitempty"`
	ServerVersion string `json:"serverVersion,omitempty"`
}

// ConnectResult 连接成功后的结果。
type ConnectResult struct {
	Version string `json:"version"`
}

// QueryRequest SQL 查询请求。
type QueryRequest struct {
	ConnectionID string `json:"connectionId"`
	Database     string `json:"database,omitempty"`
	Schema       string `json:"schema,omitempty"`
	SQL          string `json:"sql"`
	Limit        int    `json:"limit,omitempty"`
}

// QueryResult SQL 查询结果。
type QueryResult struct {
	Columns      []string `json:"columns"`
	Rows         [][]any  `json:"rows"`
	RowCount     int      `json:"rowCount"`
	AffectedRows int64    `json:"affectedRows,omitempty"`
	DurationMs   int64    `json:"durationMs"`
	Error        string   `json:"error,omitempty"`
}

// ColumnDef 列定义。
type ColumnDef struct {
	Name            string  `json:"name"`
	Type            string  `json:"type"`
	Nullable        bool    `json:"nullable"`
	DefaultValue    *string `json:"defaultValue"`
	Comment         string  `json:"comment,omitempty"`
	IsPrimary       bool    `json:"isPrimary,omitempty"`
	IsUnique        bool    `json:"isUnique,omitempty"`
	IsAutoIncrement bool    `json:"isAutoIncrement,omitempty"`
}

// IndexDef 索引定义。
type IndexDef struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
	Type    string   `json:"type"`
}

// ForeignKeyDef 外键定义。
type ForeignKeyDef struct {
	Name      string `json:"name"`
	Column    string `json:"column"`
	RefTable  string `json:"refTable"`
	RefColumn string `json:"refColumn"`
	OnDelete  string `json:"onDelete,omitempty"`
	OnUpdate  string `json:"onUpdate,omitempty"`
}

// TableSchema 表结构。
type TableSchema struct {
	Table       string          `json:"table"`
	Schema      string          `json:"schema,omitempty"`
	Columns     []ColumnDef     `json:"columns"`
	Indexes     []IndexDef      `json:"indexes"`
	ForeignKeys []ForeignKeyDef `json:"foreignKeys"`
	Comment     string          `json:"comment,omitempty"`
	Engine      string          `json:"engine,omitempty"`
	Charset     string          `json:"charset,omitempty"`
	RowCount    *int64          `json:"rowCount"`
}

// SchemaChange 结构变更请求。
type SchemaChange struct {
	ConnectionID string      `json:"connectionId"`
	Database     string      `json:"database"`
	Schema       string      `json:"schema,omitempty"`
	Table        string      `json:"table"`
	Original     TableSchema `json:"original"`
	Modified     TableSchema `json:"modified"`
}

// CreateTableColumn 新建数据表的列。
type CreateTableColumn struct {
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	Nullable      bool    `json:"nullable"`
	Primary       bool    `json:"primary,omitempty"`
	AutoIncrement bool    `json:"autoIncrement,omitempty"`
	DefaultValue  *string `json:"defaultValue"`
}

// CreateTableSpec 新建数据表定义。
type CreateTableSpec struct {
	Name    string              `json:"name"`
	Columns []CreateTableColumn `json:"columns"`
}

// PendingChange 数据网格中的一条待提交变更。
type PendingChange struct {
	ID     string            `json:"id"`
	Kind   PendingChangeKind `json:"kind"`
	Table  string            `json:"table"`
	PK     map[string]any    `json:"pk"`
	Column string            `json:"column,omitempty"`
	Value  any               `json:"value,omitempty"`
	Row    map[string]any    `json:"row,omitempty"`
}

// ObjectKind 数据库对象类型。
type ObjectKind string

const (
	ObjectTable     ObjectKind = "table"
	ObjectView      ObjectKind = "view"
	ObjectProcedure ObjectKind = "procedure"
	ObjectFunction  ObjectKind = "function"
	ObjectTrigger   ObjectKind = "trigger"
)

// DbObject 一个数据库对象。
type DbObject struct {
	Name   string     `json:"name"`
	Schema string     `json:"schema,omitempty"`
	Kind   ObjectKind `json:"kind"`
	Detail string     `json:"detail,omitempty"`
}

// Catalog 用于 SQL 补全的表与列元数据。
type Catalog struct {
	Tables  []string            `json:"tables"`
	Columns map[string][]string `json:"columns"`
}

// QueryHistoryEntry 一条查询历史。
type QueryHistoryEntry struct {
	ID           string `json:"id"`
	ConnectionID string `json:"connectionId"`
	Database     string `json:"database,omitempty"`
	Schema       string `json:"schema,omitempty"`
	SQL          string `json:"sql"`
	OK           bool   `json:"ok"`
	DurationMs   int64  `json:"durationMs"`
	CreatedAt    int64  `json:"createdAt"`
}

// SqlSnippet 一个 SQL 片段。
type SqlSnippet struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	SQL          string `json:"sql"`
	ConnectionID string `json:"connectionId,omitempty"`
	CreatedAt    int64  `json:"createdAt"`
}

// RedisCommandResult Redis 命令台结果。
type RedisCommandResult struct {
	Type  string `json:"type"` // string / array / map / number
	Value any    `json:"value"`
}

// MongoIndexDef 一个 MongoDB 索引。
type MongoIndexDef struct {
	Name   string `json:"name"`
	Keys   string `json:"keys"`
	Unique bool   `json:"unique"`
}

// ImportColumnMapping 导入时文件列到目标列的映射。
type ImportColumnMapping struct {
	Source int    `json:"source"`
	Target string `json:"target"`
}

// ImportOptions 导入选项。
type ImportOptions struct {
	Path        string                `json:"path"`
	Sheet       string                `json:"sheet,omitempty"`
	HasHeader   bool                  `json:"hasHeader"`
	Delimiter   string                `json:"delimiter,omitempty"`
	Encoding    string                `json:"encoding,omitempty"`
	EmptyAsNull bool                  `json:"emptyAsNull"`
	Mapping     []ImportColumnMapping `json:"mapping"`
	Mode        string                `json:"mode"` // append | truncate
}

// ImportPreview 导入预览。
type ImportPreview struct {
	Headers   []string   `json:"headers"`
	Rows      [][]string `json:"rows"`
	TotalRows int        `json:"totalRows"`
	Sheets    []string   `json:"sheets,omitempty"`
}

// ImportResult 导入结果。
type ImportResult struct {
	Total    int      `json:"total"`
	Imported int      `json:"imported"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors,omitempty"`
}

// MongoDoc 一条 MongoDB 文档。
type MongoDoc struct {
	ID      string            `json:"_id"`
	Raw     string            `json:"raw"`
	Preview map[string]string `json:"preview"`
}

// MongoDocResult MongoDB 文档分页结果。
type MongoDocResult struct {
	Docs     []MongoDoc `json:"docs"`
	Total    int64      `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"pageSize"`
}

// RedisKeyInfo Redis 键信息。
type RedisKeyInfo struct {
	Key  string `json:"key"`
	Type string `json:"type"`
	TTL  int64  `json:"ttl"`
	Size int64  `json:"size"`
}

// RedisValue Redis 键值。
type RedisValue struct {
	Key   string `json:"key"`
	Type  string `json:"type"`
	TTL   int64  `json:"ttl"`
	Value any    `json:"value"`
}

// RedisStats Redis 库统计。
type RedisStats struct {
	Keys   int64  `json:"keys"`
	Memory string `json:"memory"`
}

// ERNode ER 图节点。
type ERNode struct {
	ID      string      `json:"id"`
	Table   string      `json:"table"`
	Schema  string      `json:"schema,omitempty"`
	Columns []ColumnDef `json:"columns"`
}

// EREdge ER 图连线。
type EREdge struct {
	ID         string `json:"id"`
	From       string `json:"from"`
	FromColumn string `json:"fromColumn"`
	To         string `json:"to"`
	ToColumn   string `json:"toColumn"`
}

// ERDiagram ER 图。
type ERDiagram struct {
	Nodes []ERNode `json:"nodes"`
	Edges []EREdge `json:"edges"`
}

// AppSettings 应用设置。
type AppSettings struct {
	Theme             ThemeMode  `json:"theme"`
	ThemeStyle        ThemeStyle `json:"themeStyle"`
	Accent            string     `json:"accent"`
	Density           Density    `json:"density"`
	Language          Language   `json:"language"`
	EditorLigatures   bool       `json:"editorLigatures"`
	ShowDbColorLabels bool       `json:"showDbColorLabels"`
	DefaultLimit      int        `json:"defaultLimit"`
	DefaultPageSize   int        `json:"defaultPageSize"`
	SidebarWidth      int        `json:"sidebarWidth"`
	ResultPaneHeight  int        `json:"resultPaneHeight"`
	PinnedConnections []string   `json:"pinnedConnections,omitempty"`
	VirtualScroll     bool       `json:"virtualScroll"`
}

// UpdateState 自动更新状态快照。
type UpdateState struct {
	Status         UpdateStatus `json:"status"`
	CurrentVersion string       `json:"currentVersion"`
	LatestVersion  string       `json:"latestVersion,omitempty"`
	ReleaseDate    string       `json:"releaseDate,omitempty"`
	ReleaseNotes   string       `json:"releaseNotes,omitempty"`
	Percent        float64      `json:"percent,omitempty"`
	Transferred    int64        `json:"transferred,omitempty"`
	Total          int64        `json:"total,omitempty"`
	BytesPerSecond float64      `json:"bytesPerSecond,omitempty"`
	Error          string       `json:"error,omitempty"`
}

// DefaultSettings 返回与历史版本一致的默认设置。
func DefaultSettings() AppSettings {
	return AppSettings{
		Theme:             ThemeLight,
		ThemeStyle:        StyleCool,
		Accent:            "#3A66E2",
		Density:           DensityComfy,
		Language:          LanguageZH,
		EditorLigatures:   true,
		ShowDbColorLabels: true,
		DefaultLimit:      200,
		DefaultPageSize:   100,
		SidebarWidth:      280,
		ResultPaneHeight:  44,
		VirtualScroll:     true,
	}
}

// DefaultPort 返回各数据库类型的默认端口。
func DefaultPort(t DbType) int {
	switch t {
	case TypeMySQL:
		return 3306
	case TypePostgres:
		return 5432
	case TypeMongo, TypeMongoSRV:
		return 27017
	case TypeRedis:
		return 6379
	default:
		return 0
	}
}
