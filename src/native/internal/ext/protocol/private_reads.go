package protocol

import (
	"context"
	"sync/atomic"
)

// PrivateReads records that work the host dispatched for an AI turn, such as an extension's AI tool, read private data
// through its nested service calls: the clipboard or its history, secrets, files, the selection or the screen. The
// dispatcher reads it after the call, so the call's result is private for the rest of the turn.
type PrivateReads struct {
	read atomic.Bool
}

// Read reports whether a private read was recorded.
func (p *PrivateReads) Read() bool {
	return p != nil && p.read.Load()
}

type privateReadsKey struct{}

// WithPrivateReads returns ctx carrying reads, which every nested service call made under ctx marks.
func WithPrivateReads(ctx context.Context, reads *PrivateReads) context.Context {
	return context.WithValue(ctx, privateReadsKey{}, reads)
}

// PrivateReadsOf returns the record ctx carries, or nil. Work nested under a dispatch shares its caller's record, so a
// private read anywhere below the outermost dispatch is seen at once by every later nested admission.
func PrivateReadsOf(ctx context.Context) *PrivateReads {
	reads, _ := ctx.Value(privateReadsKey{}).(*PrivateReads)
	return reads
}

// MarkPrivateRead records a private read on the record ctx carries, if any. A nested dispatch marks its caller's record
// too, so the mark reaches the outermost call.
func MarkPrivateRead(ctx context.Context) {
	if reads, ok := ctx.Value(privateReadsKey{}).(*PrivateReads); ok && reads != nil {
		reads.read.Store(true)
	}
}

type callerScopeKey struct{}

// WithCallerScope returns ctx marked as the work of a caller whose end must also end the request's nested service
// calls, such as an AI turn: a Stop of the turn cancels the extension's in-flight service work, not only the wait for
// its answer.
func WithCallerScope(ctx context.Context) context.Context {
	return context.WithValue(ctx, callerScopeKey{}, ctx)
}

// CallerScopeOf returns the caller context WithCallerScope marked, or nil.
func CallerScopeOf(ctx context.Context) context.Context {
	scope, _ := ctx.Value(callerScopeKey{}).(context.Context)
	return scope
}

// NestedServiceContext is the context of a request's nested service calls: the request's values without its deadline
// or cancellation, since a wait for the user's answer outlives the request's budget, but ended with the caller's scope
// when the request carries one. The caller calls release once the request is answered.
func NestedServiceContext(ctx context.Context) (nested context.Context, release func()) {
	nested = context.WithoutCancel(ctx)
	scope := CallerScopeOf(ctx)
	if scope == nil {
		return nested, func() {}
	}
	nested, cancel := context.WithCancelCause(nested)
	stop := context.AfterFunc(scope, func() { cancel(context.Cause(scope)) })
	return nested, func() {
		stop()
		cancel(context.Canceled)
	}
}
