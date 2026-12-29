package manager

import (
	"github.com/stretchr/testify/require"
	"github.com/viant/assertly"
	"github.com/viant/endly/model"
	"github.com/viant/endly/model/msg"
	"github.com/viant/endly/service/testing/validator"
	"strings"
	"testing"
)

func TestCompactEventsKeepFailuresAndCounts(t *testing.T) {
	action := msg.NewEvent(&model.Activity{MetaTag: &model.MetaTag{TagID: "a"}, Service: "service", Action: "read", Request: map[string]any{"value": "fixture"}})
	full := snapshotEvent(action, false)
	require.Contains(t, full.Value, "Request")
	small := snapshotEvent(action, true)
	require.NotContains(t, small.Value, "Request")
	require.Equal(t, "read", small.Activity.Action)
	end := snapshotEvent(msg.NewEvent(model.NewActivityEndEvent(action.Value())), true)
	require.True(t, end.ActivityEnd)
	require.Nil(t, end.Value)
	assertion := &validator.AssertResponse{Validation: &assertly.Validation{PassedCount: 12}}
	passed := snapshotEvent(msg.NewEvent(assertion), true)
	require.Equal(t, 12, passed.PassedAssertions)
	require.Nil(t, passed.Value)
	assertion.FailedCount = 1
	failed := snapshotEvent(msg.NewEvent(assertion), true)
	require.Equal(t, 12, failed.PassedAssertions)
	require.Equal(t, 1, failed.FailedAssertions)
	require.NotNil(t, failed.Value)
	err := snapshotEvent(msg.NewEvent(&msg.ErrorEvent{Error: "broken request"}), true)
	require.NotNil(t, err.Value)
	require.NotEmpty(t, err.Messages)
}

func BenchmarkActivitySnapshot(b *testing.B) {
	e := msg.NewEvent(&model.Activity{MetaTag: &model.MetaTag{}, Action: "prepare", Request: map[string]any{"payload": strings.Repeat("x", 65536)}})
	for _, compact := range []bool{false, true} {
		b.Run(map[bool]string{false: "full", true: "compact"}[compact], func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				snapshotEvent(e, compact)
			}
		})
	}
}
