package toolservers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

type seenRequest struct {
	method, path, query, authorization string
}

// TestHTTPServerReceivesTheCredentialOnlyAtTheApprovedTarget runs the SDK's Streamable HTTP client against the SDK's
// server through the bound port: the initialize POST, the stream GET, the call and the session DELETE all go to the
// exact approved path and query, each with the bound credential.
func TestHTTPServerReceivesTheCredentialOnlyAtTheApprovedTarget(t *testing.T) {
	echo := newEchoServer()
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return echo.server("", func() {}) }, nil)
	var mu sync.Mutex
	var seen []seenRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, seenRequest{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")})
		mu.Unlock()
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	config := `{"mcpServers": {"remote": {"type": "http", "url": "` + server.URL + `/mcp?tenant=a",
		"headers": {"Authorization": "Bearer ${secret:api-key}"}}}}`
	h := newHostHarness(t, config)
	port := &fake.ToolServerHTTP{Transport: server.Client().Transport}
	h.host.deps.HTTP = port
	h.host.deps.Asker = &allowAll{}
	plan := h.approve("remote")
	sink := Sink{Kind: SinkHeader, Name: "Authorization"}
	if err := StoreCredential(h.keychain, h.ledger, plan, sink, Reference{Kind: ReferenceSecret, Name: "api-key"}, []byte("k1")); err != nil {
		t.Fatal(err)
	}
	caller := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	result, err := h.host.Invoke(context.Background(), caller, ToolRef{ServerID: "remote", Tool: "echo"}, []byte(`{"q":1}`))
	if err != nil || !strings.Contains(string(result.Content), `{\"q\":1}`) {
		t.Fatalf("Invoke = %s, %v", result.Content, err)
	}
	h.host.RetireAll()

	mu.Lock()
	defer mu.Unlock()
	methods := map[string]bool{}
	for _, request := range seen {
		methods[request.method] = true
		if request.path != "/mcp" || request.query != "tenant=a" || request.authorization != "Bearer k1" {
			t.Errorf("request %+v left the approved target or lacked the credential", request)
		}
	}
	if !methods[http.MethodPost] || !methods[http.MethodDelete] {
		t.Errorf("methods = %v, want the POSTs and the session DELETE", methods)
	}
	if bindings := port.Bindings(); len(bindings) != 1 || bindings[0].Target.URL != server.URL+"/mcp?tenant=a" {
		t.Errorf("bindings = %+v", bindings)
	}
}
