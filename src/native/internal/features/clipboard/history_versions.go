package clipboard

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"time"
)

// ErrVersionChanged refuses a change to items that changed or left the history since they were read.
var ErrVersionChanged = errors.New("clipboard: an item changed or left the history since it was read")

// ItemVersion names one history item as a reader saw it: its id and the version of its content.
type ItemVersion struct {
	ID      string
	Version string
}

// Version is a digest of what an entry holds: its kind, text, markup, files and picture. An item can keep its id while
// its content changes, such as text copied again with other spaces around it, and then it has a new version.
func (e Entry) Version() string {
	digest := sha256.New()
	for _, part := range []string{string(e.Kind), e.Text, e.Original, e.ImageRef} {
		writeVersionPart(digest, part)
	}
	fmt.Fprintf(digest, "%d;", len(e.Paths))
	for _, path := range e.Paths {
		writeVersionPart(digest, path)
	}
	return hex.EncodeToString(digest.Sum(nil))[:HashLength]
}

// writeVersionPart writes one part with its length, so no two lists of parts write the same bytes.
func writeVersionPart(digest hash.Hash, part string) {
	fmt.Fprintf(digest, "%d:%s", len(part), part)
}

// VersionOf names entry as it is now.
func VersionOf(entry Entry) ItemVersion {
	return ItemVersion{ID: entry.ID, Version: entry.Version()}
}

// GetVersion returns the entry of item when it still holds the content of item's version.
func (h *History) GetVersion(item ItemVersion) (Entry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.byID[item.ID]
	if !ok || r.entry.Version() != item.Version {
		return Entry{}, false
	}
	return r.entry, true
}

// RemoveVersions deletes every item when each still holds the content of its version, all of them or none, in one
// change. It returns ErrVersionChanged, and removes nothing, when any item changed or left the history.
func (h *History) RemoveVersions(items []ItemVersion) (int, error) {
	removed := 0
	var changed error
	err := h.mutate(func(time.Time) bool {
		drop := map[*record]bool{}
		for _, item := range items {
			r, ok := h.byID[item.ID]
			if !ok || r.entry.Version() != item.Version {
				changed = ErrVersionChanged
				return false
			}
			drop[r] = true
		}
		removed = h.dropLocked(drop)
		return removed > 0
	})
	if changed != nil {
		return 0, changed
	}
	return removed, err
}
