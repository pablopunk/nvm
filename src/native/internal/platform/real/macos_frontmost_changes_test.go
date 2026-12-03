package real

import (
	"context"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestFrontmostRecordsAreParsedAndOtherLinesSkipped(t *testing.T) {
	cases := []struct {
		line string
		want platform.WindowApp
		ok   bool
	}{
		{`{"type":"frontmost","pid":42,"bundleId":"com.apple.Notes","name":"Notes"}`, platform.WindowApp{PID: 42, BundleID: "com.apple.Notes", Name: "Notes"}, true},
		{`{"type":"frontmost","pid":7,"name":"Helper","extra":true}`, platform.WindowApp{PID: 7, Name: "Helper"}, true},
		{`{"type":"launched","pid":42,"bundleId":"com.apple.Notes"}`, platform.WindowApp{}, false},
		{`{"type":"frontmost","pid":42}`, platform.WindowApp{}, false},
		{`not json`, platform.WindowApp{}, false},
	}
	for _, c := range cases {
		got, ok := parseFrontmostRecord([]byte(c.line))
		if got != c.want || ok != c.ok {
			t.Errorf("parse %s = %+v %v, want %+v %v", c.line, got, ok, c.want, c.ok)
		}
	}
}

func TestMacWatchRunsTheHelperSubcommandAndReportsItsFrontmostRecords(t *testing.T) {
	var gotBinary string
	var gotArgs []string
	stream := func(_ context.Context, binary string, args []string, line func([]byte)) error {
		gotBinary, gotArgs = binary, args
		for _, text := range []string{
			`{"type":"frontmost","pid":1,"bundleId":"a"}`,
			`{"type":"future-record"}`,
			`{"type":"launched","pid":3,"bundleId":"c"}`,
			`{"type":"frontmost","pid":2,"bundleId":"b"}`,
		} {
			line([]byte(text))
		}
		return errHelperStreamEnded
	}
	shared := newSharedHelperStream("/helper", workspaceWatchArgs, stream, isFrontmostRecord)
	var seen []string
	err := macFrontmostChanges{subscribe: shared.Subscribe}.Watch(context.Background(), func(app platform.WindowApp) {
		seen = append(seen, app.BundleID)
	})
	if err != errHelperStreamEnded {
		t.Fatalf("err = %v, want the stream's stop", err)
	}
	if gotBinary != "/helper" || !slices.Equal(gotArgs, workspaceWatchArgs) {
		t.Fatalf("ran %s %v", gotBinary, gotArgs)
	}
	if !slices.Equal(seen, []string{"a", "b"}) {
		t.Fatalf("reported %v, want a, b", seen)
	}
}
