package real

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// helperEventFrontmost is the type of the record that names the app that came to the front.
const helperEventFrontmost = "frontmost"

// helperEventRecord is one JSON line of a streaming helper. Type names the record; readers skip types they do not
// know, so the helper can add records without breaking an older reader.
type helperEventRecord struct {
	Type     string `json:"type"`
	PID      int    `json:"pid"`
	BundleID string `json:"bundleId"`
	Name     string `json:"name"`
	// Incarnation is the helper's name for one running app (its run's nonce and a number), on lifecycle records.
	Incarnation string `json:"incarnation"`
}

// macFrontmostChanges reports the front app from the Swift helper's workspace activation notifications.
type macFrontmostChanges struct {
	subscribe helperLineSubscription
}

// Watch streams the helper's frontmost records into changed until ctx ends or the helper stops.
func (m macFrontmostChanges) Watch(ctx context.Context, changed func(platform.WindowApp)) error {
	return m.subscribe(ctx, func(line []byte) {
		if app, ok := parseFrontmostRecord(line); ok {
			changed(app)
		}
	})
}

// parseFrontmostRecord reads one helper line as a front app. Lines of other types, unreadable lines and records that
// name no app are skipped.
func parseFrontmostRecord(line []byte) (platform.WindowApp, bool) {
	record, ok := parseHelperEventRecord(line)
	if !ok || record.Type != helperEventFrontmost {
		return platform.WindowApp{}, false
	}
	return record.app(), true
}

// isFrontmostRecord reports whether a helper line names the app in front: the state a later subscriber is replayed.
func isFrontmostRecord(line []byte) bool {
	_, ok := parseFrontmostRecord(line)
	return ok
}

// parseHelperEventRecord reads one helper line. Unreadable lines and records that name no app are skipped.
func parseHelperEventRecord(line []byte) (helperEventRecord, bool) {
	var record helperEventRecord
	if json.Unmarshal(line, &record) != nil || (record.BundleID == "" && record.Name == "") {
		return helperEventRecord{}, false
	}
	return record, true
}

func (r helperEventRecord) app() platform.WindowApp {
	return platform.WindowApp{PID: r.PID, BundleID: r.BundleID, Name: r.Name}
}
