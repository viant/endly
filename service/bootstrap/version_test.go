package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMinEndlyVersionBeforeEntryCompilation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "run.yaml")
	for _, minimum := range []string{"9999.0.0", "latest"} {
		contents := "minEndlyVersion: \"" + minimum + "\"\npipeline:\n  use: @missing.yaml\n"
		require.NoError(t, os.WriteFile(file, []byte(contents), 0600))
		_, err := getRunRequestWithOptions(map[string]string{"r": file})
		require.ErrorContains(t, err, "minEndlyVersion")
		require.ErrorContains(t, err, minimum)
		require.ErrorContains(t, err, "run.yaml")
	}
}
