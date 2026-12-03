package real

import (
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
		{`{"type":"launched","pid":42,"bundleId":"com.apple.Notes","name":"Notes","incarnation":7}`, platform.AppLifecycleEvent{Kind: platform.AppLaunched, App: notes, Incarnation: 7}, true},
		{`{"type":"terminated","pid":42,"bundleId":"com.apple.Notes","name":"Notes","incarnation":7,"path":"/Applications/Notes.app"}`, platform.AppLifecycleEvent{Kind: platform.AppTerminated, App: notes, Incarnation: 7}, true},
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
