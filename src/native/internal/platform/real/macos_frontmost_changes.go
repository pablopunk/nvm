package real

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// frontmostWatchArgs is the helper subcommand that prints one record for the app in front when it starts, then one
// for each app that comes to the front, until it is stopped. It needs no Accessibility access.
var frontmostWatchArgs = []string{"frontmost", "watch"}

// helperEventFrontmost is the type of the record that names the app that came to the front.
const helperEventFrontmost = "frontmost"

// helperEventRecord is one JSON line of a streaming helper. Type names the record; readers skip types they do not
// know, so the helper can add records (such as app launches) without breaking an older reader.
type helperEventRecord struct {
	Type     string `json:"type"`
	PID      int    `json:"pid"`
	BundleID string `json:"bundleId"`
	Name     string `json:"name"`
}

// macFrontmostChanges reports the front app from the Swift helper's workspace activation notifications.
type macFrontmostChanges struct {
	binary string
	stream helperLineStream
}

// Watch streams the helper's frontmost records into changed until ctx ends or the helper stops.
func (m macFrontmostChanges) Watch(ctx context.Context, changed func(platform.WindowApp)) error {
	return m.stream(ctx, m.binary, frontmostWatchArgs, func(line []byte) {
		if app, ok := parseFrontmostRecord(line); ok {
			changed(app)
		}
	})
}

// parseFrontmostRecord reads one helper line as a front app. Lines of other types, unreadable lines and records that
// name no app are skipped.
func parseFrontmostRecord(line []byte) (platform.WindowApp, bool) {
	var record helperEventRecord
	if json.Unmarshal(line, &record) != nil || record.Type != helperEventFrontmost {
		return platform.WindowApp{}, false
	}
	if record.BundleID == "" && record.Name == "" {
		return platform.WindowApp{}, false
	}
	return platform.WindowApp{PID: record.PID, BundleID: record.BundleID, Name: record.Name}, true
}
