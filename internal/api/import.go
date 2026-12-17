package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/ly215684/onedb/internal/db"
	"github.com/ly215684/onedb/internal/model"
)

// ImportService 负责 CSV / Excel 整表导入。
type ImportService struct {
	manager *db.Manager
	win     *mygo.Window
}

// maxImportRows 单次导入行数上限。
const maxImportRows = 200000

// PickFile 打开原生文件对话框选择导入文件，取消时返回空串。
func (s *ImportService) PickFile(ctx context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: s.win,
		Title:  "选择导入文件",
		Filters: []mygo.FileFilter{
			{Name: "CSV / Excel", Extensions: []string{"csv", "xlsx", "xlsm"}},
		},
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

// Preview 解析文件并返回表头、前 50 行与总行数。
func (s *ImportService) Preview(ctx context.Context, opts model.ImportOptions) (model.ImportPreview, error) {
	headers, rows, sheets, err := parseImportFile(opts)
	if err != nil {
		return model.ImportPreview{}, err
	}
	out := model.ImportPreview{Headers: headers, Sheets: sheets, TotalRows: len(rows)}
	limit := len(rows)
	if limit > 50 {
		limit = 50
	}
	out.Rows = rows[:limit]
	if out.Rows == nil {
		out.Rows = [][]string{}
	}
	return out, nil
}

// Run 执行导入，全部合法后在一个事务内写入。
func (s *ImportService) Run(ctx context.Context, id string, database string, schema string, table string, opts model.ImportOptions) (model.ImportResult, error) {
	if len(opts.Mapping) == 0 {
		return model.ImportResult{}, fmt.Errorf("请至少映射一列")
	}
	_, rows, _, err := parseImportFile(opts)
	if err != nil {
		return model.ImportResult{}, err
	}
	if len(rows) > maxImportRows {
		return model.ImportResult{}, fmt.Errorf("数据行数 %d 超过单次导入上限 %d", len(rows), maxImportRows)
	}
	tableSchema, err := s.manager.GetTableSchema(ctx, id, database, schema, table)
	if err != nil {
		return model.ImportResult{}, err
	}
	known := map[string]model.ColumnDef{}
	for _, column := range tableSchema.Columns {
		known[column.Name] = column
	}
	targets := make([]string, 0, len(opts.Mapping))
	hasTarget := map[string]bool{}
	for _, m := range opts.Mapping {
		if m.Target == "" {
			continue
		}
		if _, ok := known[m.Target]; !ok {
			return model.ImportResult{}, fmt.Errorf("目标列 %s 不存在", m.Target)
		}
		targets = append(targets, m.Target)
		hasTarget[m.Target] = true
	}
	if len(targets) == 0 {
		return model.ImportResult{}, fmt.Errorf("请至少映射一列")
	}
	// 非空且无默认值、非自增的列必须被映射，否则事务必然失败
	for _, column := range tableSchema.Columns {
		if column.Nullable || column.IsAutoIncrement || column.DefaultValue != nil {
			continue
		}
		if !hasTarget[column.Name] {
			return model.ImportResult{}, fmt.Errorf("列 %s 不允许为空，请为其建立映射", column.Name)
		}
	}

	result := model.ImportResult{Total: len(rows)}
	values := make([][]any, 0, len(rows))
	errors := []string{}
	for i, row := range rows {
		line := i + 1
		if opts.HasHeader {
			line = i + 2
		}
		record := make([]any, 0, len(opts.Mapping))
		rowErr := ""
		for _, m := range opts.Mapping {
			if m.Target == "" {
				continue
			}
			cell := ""
			if m.Source >= 0 && m.Source < len(row) {
				cell = row[m.Source]
			}
			column := known[m.Target]
			if cell == "" && !column.Nullable && column.DefaultValue == nil && !column.IsAutoIncrement {
				rowErr = fmt.Sprintf("第 %d 行：列 %s 不能为空", line, m.Target)
				break
			}
			if cell == "" && opts.EmptyAsNull {
				record = append(record, nil)
				continue
			}
			record = append(record, cell)
		}
		if rowErr != "" {
			if len(errors) < 20 {
				errors = append(errors, rowErr)
			}
			result.Failed++
			continue
		}
		values = append(values, record)
	}
	if result.Failed > 0 {
		result.Errors = errors
		return result, nil
	}
	if opts.Mode == "truncate" {
		if err := s.manager.TruncateTable(ctx, id, database, schema, table); err != nil {
			return model.ImportResult{}, err
		}
	}
	affected, err := s.manager.InsertRows(ctx, id, database, schema, table, targets, values)
	if err != nil {
		return model.ImportResult{Total: len(rows), Failed: len(rows), Errors: []string{err.Error()}}, err
	}
	result.Imported = int(affected)
	return result, nil
}

// parseImportFile 按扩展名解析 CSV 或 Excel，返回表头、数据行与工作表列表。
func parseImportFile(opts model.ImportOptions) ([]string, [][]string, []string, error) {
	if opts.Path == "" {
		return nil, nil, nil, fmt.Errorf("请先选择文件")
	}
	ext := strings.ToLower(filepath.Ext(opts.Path))
	if ext == ".csv" {
		headers, rows, err := parseCSV(opts)
		return headers, rows, nil, err
	}
	if ext == ".xlsx" || ext == ".xlsm" {
		return parseExcel(opts)
	}
	return nil, nil, nil, fmt.Errorf("不支持的文件类型 %s，仅支持 csv / xlsx / xlsm", ext)
}

func parseCSV(opts model.ImportOptions) ([]string, [][]string, error) {
	data, err := os.ReadFile(opts.Path)
	if err != nil {
		return nil, nil, err
	}
	text := string(data)
	if strings.EqualFold(opts.Encoding, "gbk") {
		decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(data)
		if err != nil {
			return nil, nil, fmt.Errorf("GBK 解码失败: %w", err)
		}
		text = string(decoded)
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	reader.FieldsPerRecord = -1
	delimiter := opts.Delimiter
	if delimiter == "" {
		delimiter = ","
	}
	if delimiter == "\\t" {
		delimiter = "\t"
	}
	reader.Comma = []rune(delimiter)[0]
	records, err := reader.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	headers, rows := splitHeader(records, opts.HasHeader)
	return headers, rows, nil
}

func parseExcel(opts model.ImportOptions) ([]string, [][]string, []string, error) {
	file, err := excelize.OpenFile(opts.Path)
	if err != nil {
		return nil, nil, nil, err
	}
	defer file.Close()
	sheets := file.GetSheetList()
	sheet := opts.Sheet
	if sheet == "" && len(sheets) > 0 {
		sheet = sheets[0]
	}
	if sheet == "" {
		return nil, nil, sheets, fmt.Errorf("文件中没有工作表")
	}
	records, err := file.GetRows(sheet)
	if err != nil {
		return nil, nil, sheets, err
	}
	headers, rows := splitHeader(records, opts.HasHeader)
	return headers, rows, sheets, nil
}

// splitHeader 按是否有表头拆分记录。
func splitHeader(records [][]string, hasHeader bool) ([]string, [][]string) {
	if len(records) == 0 {
		return []string{}, [][]string{}
	}
	if hasHeader {
		headers := records[0]
		rows := records[1:]
		if rows == nil {
			rows = [][]string{}
		}
		return headers, rows
	}
	width := 0
	for _, record := range records {
		if len(record) > width {
			width = len(record)
		}
	}
	headers := make([]string, width)
	for i := range headers {
		headers[i] = fmt.Sprintf("列%d", i+1)
	}
	return headers, records
}