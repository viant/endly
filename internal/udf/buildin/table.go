package buildin

import (
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/viant/toolbox"
	"github.com/viant/toolbox/data"
	"github.com/xuri/excelize/v2"
)

// CSVTable decodes an optional BOM and preserves header order and text values.
func CSVTable(source interface{}, _ data.Map) (interface{}, error) {
	input := strings.TrimPrefix(toolbox.AsString(source), "\uFEFF")
	rows, err := csv.NewReader(strings.NewReader(input)).ReadAll()
	if err != nil {
		return nil, err
	}
	return namedTable(rows)
}

// XLSXTable reads the first worksheet using its displayed cell values.
func XLSXTable(source interface{}, _ data.Map) (interface{}, error) {
	book, err := excelize.OpenReader(strings.NewReader(toolbox.AsString(source)))
	if err != nil {
		return nil, err
	}
	defer book.Close()
	sheets := book.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("workbook has no worksheets")
	}
	rows, err := book.GetRows(sheets[0])
	if err != nil {
		return nil, err
	}
	return namedTable(rows)
}

func namedTable(rows [][]string) (interface{}, error) {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return nil, fmt.Errorf("missing table header")
	}
	columns := rows[0]
	seen := make(map[string]bool, len(columns))
	for _, column := range columns {
		if strings.TrimSpace(column) == "" || seen[column] {
			return nil, fmt.Errorf("empty or duplicate column %q", column)
		}
		seen[column] = true
	}
	records := make([]map[string]string, 0, len(rows)-1)
	for i, row := range rows[1:] {
		if len(row) > len(columns) {
			return nil, fmt.Errorf("row %d exceeds header width", i+2)
		}
		record := make(map[string]string, len(columns))
		// Worksheet readers omit trailing empty cells.
		for j, column := range columns {
			value := ""
			if j < len(row) {
				value = row[j]
			}
			record[column] = value
		}
		records = append(records, record)
	}
	return map[string]interface{}{"columns": columns, "rows": records}, nil
}
