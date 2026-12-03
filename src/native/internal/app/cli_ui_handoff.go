package app

import (
	"context"
	"sync"

	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

// errNotTaken is the answer to a request the UI thread did not take before the caller gave up. Nothing ran: the
// handoff guarantees the UI callback will not route it afterwards.
const errNotTaken = "the running instance did not take the request in time; nothing ran"

// uiHandoff decides, once, whether the UI thread takes a request or its caller gives up first. Taking routes and may
// start the request; giving up guarantees it never starts, so the caller can say nothing ran.
type uiHandoff struct {
	mu      sync.Mutex
	taken   bool
	dropped bool
}

func (h *uiHandoff) take() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.taken = !h.dropped
	return h.taken
}

// drop gives the request up unless the UI thread already took it, and reports whether it did.
func (h *uiHandoff) drop() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropped = !h.taken
	return h.dropped
}

// routeActionCommand routes a request on the UI thread. When ctx ends before the UI thread takes it, the request is
// dropped and never routed; once taken, its routing is awaited, since the UI thread is already running it.
func (p *App) routeActionCommand(ctx context.Context, route func() routedActionCommand) routedActionCommand {
	answer := make(chan routedActionCommand, 1)
	handoff := &uiHandoff{}
	p.onUI(func() {
		if handoff.take() {
			answer <- route()
		}
	})
	select {
	case routed := <-answer:
		return routed
	case <-ctx.Done():
		if handoff.drop() {
			return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Failed, Message: errNotTaken}}
		}
		return <-answer
	}
}
