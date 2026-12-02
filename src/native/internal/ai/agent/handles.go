package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
)

// Handles are the opaque names one turn gives host records, such as clipboard history items, in place of their ids.
// The model reads and passes back only handles, and a handle resolves only in the turn that issued it, so the model
// cannot name a record it did not find in this turn, nor carry one into another turn or chat. A handle names the record
// as the turn read it, with the version of its content, so the host can refuse to act on a record that changed since.
type Handles struct {
	mu       sync.Mutex
	byHandle map[string]handledRecord
	byRecord map[handledRecord]string
}

// handledRecord is one record a handle stands for: its kind, such as "clipboard", its host id and the version of its
// content the turn read.
type handledRecord struct {
	kind, id, version string
}

// handleRandomBytes is how much randomness a handle carries, enough that no handle is guessed.
const handleRandomBytes = 12

// Issue returns the handle of the record of kind with id at version, the same one each time in the turn. Another
// version of the record gets another handle.
func (h *Handles) Issue(kind, id, version string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	record := handledRecord{kind, id, version}
	if handle, issued := h.byRecord[record]; issued {
		return handle
	}
	if h.byHandle == nil {
		h.byHandle, h.byRecord = map[string]handledRecord{}, map[handledRecord]string{}
	}
	handle := kind + "-" + randomHandleText()
	h.byHandle[handle], h.byRecord[record] = record, handle
	return handle
}

// Resolve returns the host id and the version of the record of kind that handle names, when this turn issued it.
func (h *Handles) Resolve(kind, handle string) (id, version string, issued bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	record, issued := h.byHandle[handle]
	if !issued || record.kind != kind {
		return "", "", false
	}
	return record.id, record.version, true
}

func randomHandleText() string {
	random := make([]byte, handleRandomBytes)
	_, _ = rand.Read(random)
	return hex.EncodeToString(random)
}

type handlesKey struct{}

// WithHandles returns ctx carrying the turn's handles. The agent package sets it for every tool run; tests of a tool
// set it to share handles between runs.
func WithHandles(ctx context.Context, handles *Handles) context.Context {
	return context.WithValue(ctx, handlesKey{}, handles)
}

// HandlesFrom returns the handles of the running tool's turn, or nil when the tool runs outside a turn.
func HandlesFrom(ctx context.Context) *Handles {
	handles, _ := ctx.Value(handlesKey{}).(*Handles)
	return handles
}
