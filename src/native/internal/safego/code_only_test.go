package safego

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// A code-only report keeps the call's name and how it ended, never the error's words or the panic's value; the caller
// still gets the whole error.
func TestACodeOnlyReportCarriesNoErrorWords(t *testing.T) {
	const canary = "canary-81f0-tool-failure"
	rep := newRecordingReporter("")
	err := Run("agent.tool.read_file", func(context.Context) error { return errors.New("open " + canary) }, WithReporter(rep), WithCodeOnlyReports())
	if err == nil || !strings.Contains(err.Error(), canary) {
		t.Fatalf("the caller got %v, want the whole error", err)
	}
	_ = Run("agent.tool.read_file", func(context.Context) error { panic(canary) }, WithReporter(rep), WithCodeOnlyReports())
	failures := rep.snapshot()
	if len(failures) != 2 {
		t.Fatalf("reports = %d, want 2", len(failures))
	}
	for _, failure := range failures {
		if strings.Contains(failure.Err.Error(), canary) || !strings.Contains(failure.Err.Error(), "agent.tool.read_file") {
			t.Fatalf("report = %v, want the name and no canary", failure.Err)
		}
	}
	if !failures[1].Panic || failures[1].Stack == "" {
		t.Fatalf("the panic's report lost its kind or frames: %+v", failures[1])
	}
}
