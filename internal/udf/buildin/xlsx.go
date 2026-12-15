package buildin

import (
	"fmt"
	"strings"

	"github.com/viant/toolbox"
	"github.com/viant/toolbox/data"
	"github.com/xuri/excelize/v2"
)

// InspectXLSX turns an XLSX response into sheet metadata for assertions.
// Text responses, including a pending job's JSON, pass through unchanged.
func InspectXLSX(source interface{}, _ data.Map) (interface{}, error) {
	payload := toolbox.AsString(source)
	if !strings.HasPrefix(payload, "PK\x03\x04") {
		return source, nil
	}
	workbook, err := excelize.OpenReader(strings.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("open XLSX workbook: %w", err)
	}
	defer workbook.Close()

	sheets := workbook.GetSheetList()
	rows := make(map[string]int, len(sheets))
	for _, sheet := range sheets {
		sheetRows, err := workbook.GetRows(sheet)
		if err != nil {
			return nil, fmt.Errorf("read worksheet %q: %w", sheet, err)
		}
		rows[sheet] = len(sheetRows)
	}
	return map[string]interface{}{
		"format":     "xlsx",
		"sheetCount": len(sheets),
		"sheets":     sheets,
		"rows":       rows,
	}, nil
}
