package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
	"github.com/viant/endly/model/location"
	"github.com/xuri/excelize/v2"
)

func TestDownloadTables(t *testing.T) {
	ctx := endly.New().NewContext(nil)
	defer ctx.Close()
	dir := t.TempDir()
	csv := filepath.Join(dir, "sample.csv")
	xlsx := filepath.Join(dir, "sample.xlsx")
	require.NoError(t, os.WriteFile(csv, []byte("Code,Label\n001,North\n"), 0600))
	book := excelize.NewFile()
	defer book.Close()
	require.NoError(t, book.SetSheetRow("Sheet1", "A1", &[]string{"Code", "Label"}))
	require.NoError(t, book.SetSheetRow("Sheet1", "A2", &[]string{"001", "North"}))
	require.NoError(t, book.SaveAs(xlsx))
	for reader, path := range map[string]string{"CSVTable": csv, "XLSXTable": xlsx} {
		response := &DownloadResponse{}
		request := &DownloadRequest{Source: location.NewResource(path), Udf: reader, DestKey: reader + "Result"}
		require.NoError(t, endly.Run(ctx, request, response))
		require.Equal(t, map[string]interface{}{"columns": []string{"Code", "Label"}, "rows": []map[string]string{{"Code": "001", "Label": "North"}}}, response.Transformed)
		require.Equal(t, response.Transformed, ctx.State()[request.DestKey])
	}
}
