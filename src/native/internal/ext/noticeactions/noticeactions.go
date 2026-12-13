// Package noticeactions keeps what a click on a notification does. An extension hands the host a NotificationAction; the
// host stores it under a random identifier that is the only thing the notification carries, and runs it only through
// the command line's own door, as the extension's command. The store is saved, so a click after the app was quit and
// started again still finds its action.
//
// Layer: ext. The package imports api, store and the standard library.
package noticeactions

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/store"
)

// Bounds on what the host keeps: the newest notifications' actions, for as long as a notification may still sit in the
// notification centre.
const (
	MaxKept   = 200
	KeepFor   = 30 * 24 * time.Hour
	schemaVer = 1
)

// Entry is one remembered action: the extension that posted it and the command it runs, with its arguments.
type Entry struct {
	ExtensionID string            `json:"extensionId"`
	Command     string            `json:"command"`
	Arguments   map[string]string `json:"arguments,omitempty"`
	CreatedAt   time.Time         `json:"createdAt"`
}

// Document is the saved file.
type Document struct {
	Entries map[string]Entry `json:"entries"`
}

// DocumentIn returns the file's collection in s.
func DocumentIn(s *store.Store) *store.Collection[Document] {
	return store.Doc(s, "notification-actions.json", schemaVer, func() Document { return Document{Entries: map[string]Entry{}} })
}

// Book remembers and resolves notification actions. It is safe for concurrent use.
type Book struct {
	mu  sync.Mutex
	doc *store.Collection[Document]
	now func() time.Time
}

// New returns a book over doc. now is the clock the expiry reads.
func New(doc *store.Collection[Document], now func() time.Time) *Book {
	return &Book{doc: doc, now: now}
}

// Remember stores action for extensionID and returns the identifier the notification carries. The action is checked
// first: see api.NotificationAction.Validate.
func (b *Book) Remember(extensionID string, action api.NotificationAction) (string, error) {
	if err := action.Validate(); err != nil {
		return "", err
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	err = b.doc.Update(func(d *Document) {
		if d.Entries == nil {
			d.Entries = map[string]Entry{}
		}
		d.Entries[id] = Entry{ExtensionID: extensionID, Command: action.Command, Arguments: action.Arguments, CreatedAt: now}
		prune(d, now)
	})
	return id, err
}

// Resolve returns the action stored under id, and false for an identifier the book never issued or has forgotten.
func (b *Book) Resolve(id string) (Entry, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	d, err := b.doc.Load()
	if err != nil {
		return Entry{}, false
	}
	entry, ok := d.Entries[id]
	if !ok || b.now().Sub(entry.CreatedAt) > KeepFor {
		return Entry{}, false
	}
	return entry, true
}

// prune drops the actions past KeepFor and then the oldest ones past MaxKept.
func prune(d *Document, now time.Time) {
	for id, entry := range d.Entries {
		if now.Sub(entry.CreatedAt) > KeepFor {
			delete(d.Entries, id)
		}
	}
	for len(d.Entries) > MaxKept {
		oldest, oldestAt := "", now.Add(time.Hour)
		for id, entry := range d.Entries {
			if entry.CreatedAt.Before(oldestAt) {
				oldest, oldestAt = id, entry.CreatedAt
			}
		}
		delete(d.Entries, oldest)
	}
}

func newID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "nvm-" + hex.EncodeToString(raw), nil
}
