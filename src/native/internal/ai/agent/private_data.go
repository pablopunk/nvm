package agent

import (
	"context"
	"sync/atomic"
)

// PrivateTurnDisclosure opens the question of a call that can disclose private data a turn read, such as opening a
// link, copying text or saving a note: in such a turn it asks every time, and says so.
const PrivateTurnDisclosure = "Discloses private data this chat read: "

// PrivateData records whether a turn has read private data, such as the clipboard, a file or a private extension
// tool's result. Every call of the turn shares it, the turn's own and the nested calls of its programs. Once one of
// them reads private data the turn is private to its end: the rest of it runs no extension code, whose effects the host
// cannot see, and everything it produces from then on is live-only (see Event.Private).
type PrivateData struct {
	read atomic.Bool
}

// MarkRead records that the turn read private data.
func (p *PrivateData) MarkRead() {
	if p != nil {
		p.read.Store(true)
	}
}

// WasRead reports whether the turn read private data.
func (p *PrivateData) WasRead() bool {
	return p != nil && p.read.Load()
}

type privateDataKey struct{}

// WithPrivateData returns ctx carrying the turn's private data record. The agent package sets it for every tool run.
func WithPrivateData(ctx context.Context, private *PrivateData) context.Context {
	return context.WithValue(ctx, privateDataKey{}, private)
}

// PrivateDataFrom returns the record of the running tool's turn, or nil when the tool runs outside a turn.
func PrivateDataFrom(ctx context.Context) *PrivateData {
	private, _ := ctx.Value(privateDataKey{}).(*PrivateData)
	return private
}
