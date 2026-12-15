package buildin

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestInspectXLSX(t *testing.T) {
	workbook := excelize.NewFile()
	t.Cleanup(func() { _ = workbook.Close() })
	require.NoError(t, workbook.SetSheetName("Sheet1", "Summary"))
	_, err := workbook.NewSheet("COUNTRY")
	require.NoError(t, err)
	require.NoError(t, workbook.SetCellValue("Summary", "A1", "Summary"))
	require.NoError(t, workbook.SetCellValue("COUNTRY", "A1", "Name"))
	require.NoError(t, workbook.SetCellValue("COUNTRY", "A2", "United States"))
	bytes, err := workbook.WriteToBuffer()
	require.NoError(t, err)

	info, err := InspectXLSX(bytes.String(), nil)
	require.NoError(t, err)
	require.Equal(t, map[string]interface{}{
		"format": "xlsx", "sheetCount": 2, "sheets": []string{"Summary", "COUNTRY"},
		"rows": map[string]int{"Summary": 1, "COUNTRY": 2},
	}, info)

	pending := `{"job":{"status":"WAITING"}}`
	body, err := InspectXLSX(pending, nil)
	require.NoError(t, err)
	require.Equal(t, pending, body)
	_, err = InspectXLSX("PK\x03\x04truncated file", nil)
	require.Error(t, err)
}
