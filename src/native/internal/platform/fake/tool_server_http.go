package fake

import (
	"net/http"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ToolServerHTTP is a platform.ToolServerHTTP whose clients send through Transport, usually an httptest server's, with
// the same target, header, redirect and size rules as the real port. Bindings records every client it handed out.
type ToolServerHTTP struct {
	Transport http.RoundTripper
	mu        sync.Mutex
	bindings  []platform.ToolServerBinding
}

// Client returns a bound client that sends through Transport.
func (h *ToolServerHTTP) Client(binding platform.ToolServerBinding) *http.Client {
	h.mu.Lock()
	h.bindings = append(h.bindings, binding)
	h.mu.Unlock()
	transport := h.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	return platform.BindToolServerClient(transport, binding)
}

// Bindings returns every binding a client was made for.
func (h *ToolServerHTTP) Bindings() []platform.ToolServerBinding {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]platform.ToolServerBinding(nil), h.bindings...)
}
