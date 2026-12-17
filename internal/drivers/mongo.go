package drivers

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ly215684/onedb/internal/model"
)

// Mongo 是 MongoDB 驱动。
type Mongo struct {
	client *mongo.Client
}

// NewMongo 连接 MongoDB。
func NewMongo(ctx context.Context, uri string) (*Mongo, error) {
	opts := options.Client().ApplyURI(uri).SetServerSelectionTimeout(8e9)
	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(ctx)
		return nil, err
	}
	return &Mongo{client: client}, nil
}

// ServerVersion 返回服务端版本号。
func (m *Mongo) ServerVersion(ctx context.Context) (string, error) {
	var res bson.M
	if err := m.client.Database("admin").RunCommand(ctx, bson.D{{Key: "serverStatus", Value: 1}}).Decode(&res); err != nil {
		return "MongoDB", nil
	}
	if v, ok := res["version"].(string); ok && v != "" {
		return v, nil
	}
	return "MongoDB", nil
}

// ListDatabases 返回所有数据库。
func (m *Mongo) ListDatabases(ctx context.Context) ([]string, error) {
	names, err := m.client.ListDatabaseNames(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	if names == nil {
		names = []string{}
	}
	return names, nil
}

// ListCollections 返回库中的集合。
func (m *Mongo) ListCollections(ctx context.Context, db string) ([]string, error) {
	names, err := m.client.Database(db).ListCollectionNames(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	if names == nil {
		names = []string{}
	}
	return names, nil
}

// ListIndexes 返回集合的索引名。
func (m *Mongo) ListIndexes(ctx context.Context, db, collection string) ([]string, error) {
	cursor, err := m.client.Database(db).Collection(collection).Indexes().List(ctx)
	if err != nil {
		return nil, err
	}
	var docs []bson.M
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		if name, ok := d["name"].(string); ok {
			out = append(out, name)
		}
	}
	return out, nil
}

// CountDocuments 返回集合的文档数。
func (m *Mongo) CountDocuments(ctx context.Context, db, collection string) (int64, error) {
	return m.client.Database(db).Collection(collection).EstimatedDocumentCount(ctx)
}

var unquotedKeyRe = regexp.MustCompile(`([{,]\s*)([A-Za-z0-9_]+)\s*:`)
var singleQuotedValueRe = regexp.MustCompile(`:\s*'([^']*)'`)

// parseFilter 兼容 `{ status: 'paid' }` 这类宽松写法。
func parseFilter(filter string) bson.M {
	if strings.TrimSpace(filter) == "" {
		return bson.M{}
	}
	jsonish := unquotedKeyRe.ReplaceAllString(filter, `$1"$2":`)
	jsonish = singleQuotedValueRe.ReplaceAllString(jsonish, `: "$1"`)
	doc := bson.M{}
	if err := json.Unmarshal([]byte(jsonish), &doc); err != nil {
		return bson.M{}
	}
	return doc
}

// FindDocuments 分页查询文档。
func (m *Mongo) FindDocuments(ctx context.Context, db, collection, filter string, page, pageSize int) (model.MongoDocResult, error) {
	query := parseFilter(filter)
	col := m.client.Database(db).Collection(collection)
	total, err := col.CountDocuments(ctx, query)
	if err != nil {
		return model.MongoDocResult{}, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 100
	}
	opts := options.Find().SetSkip(int64((page - 1) * pageSize)).SetLimit(int64(pageSize))
	cursor, err := col.Find(ctx, query, opts)
	if err != nil {
		return model.MongoDocResult{}, err
	}
	var docs []bson.M
	if err := cursor.All(ctx, &docs); err != nil {
		return model.MongoDocResult{}, err
	}
	out := make([]model.MongoDoc, 0, len(docs))
	for _, d := range docs {
		preview := map[string]string{}
		count := 0
		for k, v := range d {
			if count >= 50 {
				break
			}
			if k == "_id" {
				continue
			}
			preview[k] = stringifyVal(v)
			count++
		}
		out = append(out, model.MongoDoc{
			ID:      stringifyVal(d["_id"]),
			Raw:     rawJSON(d),
			Preview: preview,
		})
	}
	return model.MongoDocResult{Docs: out, Total: total, Page: page, PageSize: pageSize}, nil
}

// InsertDocument 插入一条文档。
func (m *Mongo) InsertDocument(ctx context.Context, db, collection, docJSON string) (string, error) {
	doc := bson.M{}
	if err := json.Unmarshal([]byte(docJSON), &doc); err != nil {
		return "", fmt.Errorf("文档不是合法 JSON: %w", err)
	}
	res, err := m.client.Database(db).Collection(collection).InsertOne(ctx, doc)
	if err != nil {
		return "", err
	}
	return stringifyVal(res.InsertedID), nil
}

func docFilter(id string) bson.M {
	if oid, err := bson.ObjectIDFromHex(id); err == nil {
		return bson.M{"_id": oid}
	}
	return bson.M{"_id": id}
}

// UpdateDocumentField 更新单个文档的某个顶层字段。
func (m *Mongo) UpdateDocumentField(ctx context.Context, db, collection, docID, field, valueJSON string) (int64, error) {
	var value any
	if err := json.Unmarshal([]byte(valueJSON), &value); err != nil {
		value = valueJSON
	}
	res, err := m.client.Database(db).Collection(collection).UpdateOne(ctx, docFilter(docID), bson.M{"$set": bson.M{field: value}})
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

// DeleteDocument 删除一个文档。
func (m *Mongo) DeleteDocument(ctx context.Context, db, collection, docID string) (int64, error) {
	res, err := m.client.Database(db).Collection(collection).DeleteOne(ctx, docFilter(docID))
	if err != nil {
		return 0, err
	}
	return res.DeletedCount, nil
}

// CreateCollection 创建集合。
func (m *Mongo) CreateCollection(ctx context.Context, db, name string) error {
	return m.client.Database(db).CreateCollection(ctx, name)
}

// DropCollection 删除集合。
func (m *Mongo) DropCollection(ctx context.Context, db, name string) error {
	return m.client.Database(db).Collection(name).Drop(ctx)
}

// ClearCollection 清空集合。
func (m *Mongo) ClearCollection(ctx context.Context, db, name string) error {
	_, err := m.client.Database(db).Collection(name).DeleteMany(ctx, bson.M{})
	return err
}

// RenameCollection 重命名集合。
func (m *Mongo) RenameCollection(ctx context.Context, db, oldName, newName string) error {
	cmd := bson.D{
		{Key: "renameCollection", Value: db + "." + oldName},
		{Key: "to", Value: db + "." + newName},
	}
	return m.client.Database("admin").RunCommand(ctx, cmd).Err()
}

// DropDatabase 删除数据库。
func (m *Mongo) DropDatabase(ctx context.Context, db string) error {
	return m.client.Database(db).Drop(ctx)
}

// ---- 整体编辑 / 聚合 / 索引 ----

// ReplaceDocument 整体替换文档内容。
func (m *Mongo) ReplaceDocument(ctx context.Context, db, collection, docID, docJSON string) (int64, error) {
	doc := bson.M{}
	if err := json.Unmarshal([]byte(docJSON), &doc); err != nil {
		return 0, fmt.Errorf("文档不是合法 JSON: %w", err)
	}
	// 保留原 _id，避免替换时主键冲突
	delete(doc, "_id")
	res, err := m.client.Database(db).Collection(collection).ReplaceOne(ctx, docFilter(docID), doc)
	if err != nil {
		return 0, err
	}
	return res.ModifiedCount, nil
}

// Indexes 列出集合索引。
func (m *Mongo) Indexes(ctx context.Context, db, collection string) ([]model.MongoIndexDef, error) {
	cursor, err := m.client.Database(db).Collection(collection).Indexes().List(ctx)
	if err != nil {
		return nil, err
	}
	var docs []bson.M
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]model.MongoIndexDef, 0, len(docs))
	for _, d := range docs {
		name, _ := d["name"].(string)
		unique, _ := d["unique"].(bool)
		keys := ""
		if data, err := json.Marshal(humanize(d["key"])); err == nil {
			keys = string(data)
		}
		out = append(out, model.MongoIndexDef{Name: name, Keys: keys, Unique: unique})
	}
	return out, nil
}

// parseOrderedKeys 解析 JSON 对象并保留键顺序。
func parseOrderedKeys(input string) (bson.D, error) {
	dec := json.NewDecoder(strings.NewReader(input))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("索引键必须是 JSON 对象")
	}
	out := bson.D{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("索引键必须是字符串")
		}
		var value any
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		out = append(out, bson.E{Key: key, Value: value})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateIndex 创建索引。
func (m *Mongo) CreateIndex(ctx context.Context, db, collection, keysJSON string, unique bool) error {
	keys, err := parseOrderedKeys(keysJSON)
	if err != nil {
		return err
	}
	opts := options.Index()
	if unique {
		opts = opts.SetUnique(true)
	}
	_, err = m.client.Database(db).Collection(collection).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    keys,
		Options: opts,
	})
	return err
}

// DropIndex 删除索引。
func (m *Mongo) DropIndex(ctx context.Context, db, collection, name string) error {
	return m.client.Database(db).Collection(collection).Indexes().DropOne(ctx, name)
}

// Aggregate 执行聚合管道。
func (m *Mongo) Aggregate(ctx context.Context, db, collection, pipelineJSON string, limit int) (model.QueryResult, error) {
	pipeline := []bson.M{}
	if strings.TrimSpace(pipelineJSON) != "" {
		if err := json.Unmarshal([]byte(pipelineJSON), &pipeline); err != nil {
			return model.QueryResult{}, fmt.Errorf("管道不是合法 JSON 数组: %w", err)
		}
	}
	opts := options.Aggregate()
	if limit > 0 {
		pipeline = append(pipeline, bson.M{"$limit": limit})
	}
	cursor, err := m.client.Database(db).Collection(collection).Aggregate(ctx, pipeline, opts)
	if err != nil {
		return model.QueryResult{}, err
	}
	var docs []bson.M
	if err := cursor.All(ctx, &docs); err != nil {
		return model.QueryResult{}, err
	}
	return mongoQueryResult(docs), nil
}

func mongoQueryResult(docs []bson.M) model.QueryResult {
	cols := []string{}
	seen := map[string]bool{}
	for _, d := range docs {
		for k := range d {
			if !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	rows := make([][]any, 0, len(docs))
	for _, d := range docs {
		row := make([]any, len(cols))
		for i, c := range cols {
			v, ok := d[c]
			if !ok {
				row[i] = nil
				continue
			}
			switch v.(type) {
			case nil, string, bool, int32, int64, float64:
				row[i] = humanize(v)
			default:
				row[i] = stringifyVal(v)
			}
		}
		rows = append(rows, row)
	}
	return model.QueryResult{Columns: cols, Rows: rows, RowCount: len(rows)}
}

// Close 关闭连接。
func (m *Mongo) Close() error {
	return m.client.Disconnect(context.Background())
}

func stringifyVal(v any) string {
	switch val := v.(type) {
	case nil:
		return "null"
	case string:
		return val
	case bson.ObjectID:
		return val.Hex()
	default:
		if data, err := json.Marshal(humanize(v)); err == nil {
			return string(data)
		}
		return fmt.Sprintf("%v", v)
	}
}

// rawJSON 把文档转成去掉 $oid 包装的可读 JSON。
func rawJSON(doc bson.M) string {
	ext, err := bson.MarshalExtJSON(doc, false, false)
	if err != nil {
		if data, err2 := json.MarshalIndent(humanize(doc), "", "  "); err2 == nil {
			return string(data)
		}
		return ""
	}
	var parsed any
	if err := json.Unmarshal(ext, &parsed); err != nil {
		return string(ext)
	}
	data, err := json.MarshalIndent(humanize(parsed), "", "  ")
	if err != nil {
		return string(ext)
	}
	return string(data)
}

// humanize 把 {"$oid": "..."} 还原为十六进制字符串。
func humanize(v any) any {
	switch val := v.(type) {
	case map[string]any:
		if len(val) == 1 {
			if oid, ok := val["$oid"]; ok {
				return fmt.Sprintf("%v", oid)
			}
		}
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = humanize(item)
		}
		return out
	case bson.M:
		return humanize(map[string]any(val))
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = humanize(item)
		}
		return out
	default:
		return v
	}
}