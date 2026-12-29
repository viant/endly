package buildin

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

func TestTableFormats(t *testing.T) {
	want := map[string]interface{}{
		"columns": []string{"ID", "Label"},
		"rows":    []map[string]string{{"ID": "001", "Label": "A, B"}, {"ID": "002", "Label": ""}},
	}
	csv, err := CSVTable([]byte("\uFEFFID,Label\r\n001,\"A, B\"\r\n002,\r\n"), nil)
	require.NoError(t, err)
	require.Equal(t, want, csv)
	book := excelize.NewFile()
	defer book.Close()
	for ref, cell := range map[string]string{"A1": "ID", "B1": "Label", "A2": "001", "B2": "A, B", "A3": "002"} {
		require.NoError(t, book.SetCellStr("Sheet1", ref, cell))
	}
	buf, err := book.WriteToBuffer()
	require.NoError(t, err)
	xlsx, err := XLSXTable(buf.Bytes(), nil)
	require.NoError(t, err)
	require.Equal(t, want, xlsx)
}

func TestTableInvalid(t *testing.T) {
	for _, invalid := range []string{"", "A,A\n1,2", ",B\n1,2", "A,B\n1", "A,B\n1,2,3"} {
		_, err := CSVTable(invalid, nil)
		require.Error(t, err, invalid)
	}
	_, err := XLSXTable("invalid", nil)
	require.Error(t, err)
	_, err = namedTable([][]string{{"A"}, {"1", "2"}})
	require.Error(t, err)
}
