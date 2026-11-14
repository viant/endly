package workflow_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/viant/endly"
	_ "github.com/viant/endly/internal/udf"
	"github.com/viant/endly/model"
	"github.com/viant/endly/service/workflow"
)

func TestWorkflowWhenUsesAsMapIntegerVersion(t *testing.T) {
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			registry := endly.New()
			ctx := registry.NewContext(nil)
			defer ctx.Close()
			ctx.State()["json"] = []byte(fmt.Sprintf(`{"version":%d}`, version))
			steps := []*model.MapEntry{
				{Key: "decode", Value: map[string]interface{}{"action": "nop", "init": []string{"record = $AsMap($json)"}}},
				{Key: "accept", Value: map[string]interface{}{"action": "nop", "when": "$record.version = 1", "init": []string{"accepted = selected"}}},
				{Key: "reject", Value: map[string]interface{}{"action": "nop", "when": "$record.version != 1", "init": []string{"rejected = selected"}}},
			}
			var response workflow.RunResponse
			require.NoError(t, endly.Run(ctx, &workflow.RunRequest{Name: "integer-version", AssetURL: filepath.Join(t.TempDir(), "workflow.yaml"), SharedState: true, Inlined: &model.Inlined{Pipeline: steps}}, &response))
			state := ctx.State()
			raw, ok := state.GetValue("record.version")
			require.True(t, ok)
			require.IsType(t, int64(0), raw, "guard must exercise the native AsMap integer")
			require.Equal(t, int64(version), raw)
			require.Equal(t, version == 1, ctx.State()["accepted"] == "selected")
			require.Equal(t, version != 1, ctx.State()["rejected"] == "selected")
		})
	}
}
