package protocol

import (
	"context"
	"sync"
)

// RunAttempts counts the attempts of bounded operations one extension request makes through its nested service
// calls, such as its MCP tool calls, refused ones included.
type RunAttempts struct {
	mu     sync.Mutex
	counts map[string]int
}

type runAttemptsKey struct{}

// WithRunAttempts returns ctx carrying a fresh count for one request. The supervisor sets it on every request's nested
// service calls.
func WithRunAttempts(ctx context.Context) context.Context {
	return context.WithValue(ctx, runAttemptsKey{}, &RunAttempts{counts: map[string]int{}})
}

// TakeRunAttempt counts one attempt of kind in the request ctx belongs to and reports whether it is within limit. A
// call outside any request's count is allowed; per-extension rates still bound it.
func TakeRunAttempt(ctx context.Context, kind string, limit int) bool {
	attempts, ok := ctx.Value(runAttemptsKey{}).(*RunAttempts)
	if !ok || attempts == nil {
		return true
	}
	attempts.mu.Lock()
	defer attempts.mu.Unlock()
	attempts.counts[kind]++
	return attempts.counts[kind] <= limit
}
