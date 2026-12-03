package real

import (
	"context"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestAppLifecycleRecordsAreParsedAndOtherLinesSkipped(t *testing.T) {
	notes := platform.WindowApp{PID: 42, BundleID: "com.apple.Notes", Name: "Notes"}
	cases := []struct {
		line string
		want platform.AppLifecycleEvent
		ok   bool
	}{
		{`{"type":"launched","pid":42,"bundleId":"com.apple.Notes","name":"Notes","incarnation":"n1-7"}`, platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: notes, Incarnation: "n1-7"}, true},
		{`{"type":"terminated","pid":42,"bundleId":"com.apple.Notes","name":"Notes","incarnation":"n1-7","path":"/Applications/Notes.app"}`, platform.AppLifecycleEvent{Kind: platform.AppTerminated, App: notes, Incarnation: "n1-7"}, true},
		{`{"type":"launched","pid":42,"bundleId":"com.apple.Notes","name":"Notes"}`, platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: notes}, true},
		{`{"type":"frontmost","pid":42,"bundleId":"com.apple.Notes"}`, platform.AppLifecycleEvent{}, false},
		{`{"type":"launched","pid":42}`, platform.AppLifecycleEvent{}, false},
		{`not json`, platform.AppLifecycleEvent{}, false},
	}
	for _, c := range cases {
		got, ok := parseAppLifecycleRecord([]byte(c.line))
		if got != c.want || ok != c.ok {
			t.Errorf("parse %s = %+v %v, want %+v %v", c.line, got, ok, c.want, c.ok)
		}
	}
}

func TestMacLifecycleWatchSharesTheHelperStreamAndReportsOnlyLifecycleRecords(t *testing.T) {
	stream := func(_ context.Context, _ string, args []string, line func([]byte)) error {
		if !slices.Equal(args, workspaceWatchArgs) {
			t.Errorf("ran %v, want the workspace watch", args)
		}
		for _, text := range []string{
			`{"type":"frontmost","pid":1,"bundleId":"a"}`,
			`{"type":"launched","pid":2,"bundleId":"b","incarnation":"n1-4"}`,
			`{"type":"terminated","pid":2,"bundleId":"b","incarnation":"n1-4"}`,
		} {
			line([]byte(text))
		}
		return errHelperStreamEnded
	}
	shared := newSharedHelperStream("/helper", workspaceWatchArgs, stream, isFrontmostRecord)
	var seen []string
	err := macAppLifecycle{subscribe: shared.Subscribe}.Watch(context.Background(), func(event platform.AppLifecycleEvent) {
		seen = append(seen, string(event.Kind)+":"+event.App.BundleID)
	})
	if err != errHelperStreamEnded {
		t.Fatalf("err = %v, want the stream's stop", err)
	}
	if !slices.Equal(seen, []string{"launched:b", "terminated:b"}) {
		t.Fatalf("reported %v", seen)
	}
}
