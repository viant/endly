package cli

import (
	"bytes"
	"github.com/stretchr/testify/require"
	"github.com/viant/assertly"
	"github.com/viant/endly/model/msg"
	"github.com/viant/endly/service/testing/validator"
	"github.com/viant/endly/service/workflow"
	"testing"
)

func TestCompactRunnerKeepsCountsAndFailures(t *testing.T) {
	var out bytes.Buffer
	r := New()
	r.Renderer = NewRenderer(&out, 120)
	r.context = r.manager.NewContext(nil)
	defer r.context.Close()
	r.report = &ReportSummaryEvent{}
	r.request = &workflow.RunRequest{Compact: true}
	emit := func(value any) {
		e := msg.NewEvent(value)
		e.SetLoggable(true)
		require.NoError(t, r.reportEvent(r.context, e, WildcardFilter()))
	}
	emit(&workflow.PrintRequest{Message: "explicit output"})
	for range 100 {
		emit(&validator.AssertResponse{Validation: &assertly.Validation{TagID: "case", PassedCount: 3, Description: "large success message"}})
	}
	require.Contains(t, out.String(), "explicit output")
	require.NotContains(t, out.String(), "large success message")
	require.Equal(t, 300, r.indexedTag["case"].PassedCount)
	emit(&validator.AssertResponse{Validation: &assertly.Validation{TagID: "case", FailedCount: 1, Failures: []*assertly.Failure{{Path: "value", Message: "wrong value"}}}})
	require.True(t, r.hasValidationFailures)
	require.Equal(t, 1, r.indexedTag["case"].FailedCount)
	require.Len(t, r.indexedTag["case"].Events, 1)
	r.processEventTags()
	r.reportSummaryEvent()
	require.Contains(t, out.String(), "wrong value")
	require.Contains(t, out.String(), "FAILED")
}
