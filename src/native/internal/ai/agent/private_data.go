package agent

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
)

// PrivateTurnDisclosure opens the question of a call that can disclose private data a turn read, such as opening a
// link, copying text or saving a note: in such a turn it asks every time, and says so.
const PrivateTurnDisclosure = "Discloses private data this chat read: "

// PrivateData records whether a turn has read private data, such as the clipboard, a file or a private extension
// tool's result. Every call of the turn shares it, the turn's own and the nested calls of its programs. Once one of
// them reads private data the turn is private to its end: the rest of it runs no extension code, whose effects the host
// cannot see, and everything it produces from then on is live-only (see Event.Private).
//
// A read can name its source, such as one MCP server. Data read from a source is no secret to that source, so a call
// back to it may ask as if the turn read nothing (ReadOnlyFrom); to anything else it is private like any other read.
type PrivateData struct {
	read atomic.Bool

	mu sync.Mutex
	// unsourced records a read with no named source.
	unsourced bool
	sources   map[string]bool
}

// MarkRead records that the turn read private data from no named source.
func (p *PrivateData) MarkRead() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.unsourced = true
	p.mu.Unlock()
	p.read.Store(true)
}

// MarkReadFrom records that the turn read private data from each of sources; none at all is a read with no source.
func (p *PrivateData) MarkReadFrom(sources ...string) {
	if p == nil {
		return
	}
	if len(sources) == 0 {
		p.MarkRead()
		return
	}
	p.mu.Lock()
	if p.sources == nil {
		p.sources = map[string]bool{}
	}
	for _, source := range sources {
		p.sources[source] = true
	}
	p.mu.Unlock()
	p.read.Store(true)
}

// WasRead reports whether the turn read private data.
func (p *PrivateData) WasRead() bool {
	return p != nil && p.read.Load()
}

// ReadOnlyFrom reports whether everything private the turn read came from source, or nothing private was read.
func (p *PrivateData) ReadOnlyFrom(source string) bool {
	if !p.WasRead() {
		return true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.unsourced {
		return false
	}
	for read := range p.sources {
		if read != source {
			return false
		}
	}
	return true
}

// Sources returns the named sources the turn read private data from, sorted, and whether it also read from none.
func (p *PrivateData) Sources() (sources []string, unsourced bool) {
	if !p.WasRead() {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for source := range p.sources {
		sources = append(sources, source)
	}
	slices.Sort(sources)
	return sources, p.unsourced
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
