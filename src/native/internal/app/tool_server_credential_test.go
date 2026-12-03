package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/palette"
)

// credentialHost is a search.Host whose search field holds a typed secret and that reports when the page is left.
type credentialHost struct {
	recordingHost
	query  string
	popped chan struct{}
}

func (h *credentialHost) Query() string     { return h.query }
func (h *credentialHost) SetQuery(q string) { h.query = q }
func (h *credentialHost) Pop()              { close(h.popped) }

func appWithToolServers(t *testing.T) (*App, *toolservers.Host) {
	t.Helper()
	host := goldenToolServers(t, goldenMCPServers).Host
	p := &App{}
	p.toolServers.once.Do(func() {})
	p.toolServers.host.Store(host)
	return p, host
}

func slotState(t *testing.T, host *toolservers.Host, serverID string) string {
	t.Helper()
	overviews, err := host.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, overview := range overviews {
		if overview.ID == serverID && len(overview.Slots) == 1 {
			return overview.Slots[0].State
		}
	}
	t.Fatalf("no single-slot server %q", serverID)
	return ""
}

// TestCredentialEntryIsMaskedAndStoresOnlyInTheKeychain: the secret-entry action opens a concealed page whose row
// never shows the value; Save stores it for the server's current plan, clears the field and leaves the page, and no
// toast or row carries it.
func TestCredentialEntryIsMaskedAndStoresOnlyInTheKeychain(t *testing.T) {
	p, host := appWithToolServers(t)
	h := &credentialHost{popped: make(chan struct{})}
	p.askToolServerCredential(h, "acme.toolservers", api.ToolServerCredential{Server: "github", Kind: api.ToolServerCredentialSecret, Name: "token"})
	if len(h.pushed) != 1 {
		t.Fatalf("pushed %d pages, toasts %v; want the credential page", len(h.pushed), h.toasts)
	}
	page, ok := h.pushed[0].(*palette.View)
	if !ok || !page.Concealed {
		t.Fatalf("page = %+v; want a concealed palette page", h.pushed[0])
	}
	const secret = "ghp_typed-secret"
	h.query = secret
	rows := page.Search(secret)
	if len(rows) != 1 || strings.Contains(rows[0].Title+rows[0].Subtitle, secret) {
		t.Fatalf("rows = %+v; want one Save row that does not show the value", rows)
	}
	rows[0].Actions[0].Run(h)
	select {
	case <-h.popped:
	case <-time.After(5 * time.Second):
		t.Fatal("the page was not left after Save")
	}
	if h.query != "" {
		t.Fatal("the typed value stayed in the search field")
	}
	for _, toast := range h.toasts {
		if strings.Contains(toast, secret) {
			t.Fatalf("a toast carried the value: %q", toast)
		}
	}
	if state := slotState(t, host, "github"); state != toolservers.SlotSet {
		t.Fatalf("slot = %s; want the credential set for the current plan", state)
	}
}

func TestCredentialEntryRefusesAReferenceTheServerDoesNotUse(t *testing.T) {
	p, _ := appWithToolServers(t)
	h := &credentialHost{popped: make(chan struct{})}
	p.askToolServerCredential(h, "acme.toolservers", api.ToolServerCredential{Server: "memory", Kind: api.ToolServerCredentialSecret, Name: "token"})
	if len(h.pushed) != 0 || len(h.toasts) != 1 {
		t.Fatalf("pushed %v, toasts %v; want a refusal and no prompt", h.pushed, h.toasts)
	}
}
