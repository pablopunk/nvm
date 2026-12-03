package toolservers

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

type seenRequest struct {
	method, path, query, authorization, session string
}

// TestHTTPServerReceivesTheCredentialOnlyAtTheApprovedTarget runs the SDK's Streamable HTTP client against the SDK's
// server through the bound port: the initialize POST, the stream GET, the call and the session DELETE all go to the
// exact approved path and query, each with the bound credential.
func TestHTTPServerReceivesTheCredentialOnlyAtTheApprovedTarget(t *testing.T) {
	echo := newEchoServer()
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return echo.server("", func() {}) }, nil)
	var mu sync.Mutex
	var seen []seenRequest
	issued := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, seenRequest{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), r.Header.Get("Mcp-Session-Id")})
		first := len(seen) == 1
		mu.Unlock()
		handler.ServeHTTP(w, r)
		if first {
			mu.Lock()
			issued = w.Header().Get("Mcp-Session-Id")
			mu.Unlock()
		}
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
	if !methods[http.MethodPost] {
		t.Errorf("methods = %v, want the POSTs", methods)
	}
	assertOneDeleteOfTheIssuedSession(t, seen, issued)
	if bindings := port.Bindings(); len(bindings) != 1 || bindings[0].Target.URL != server.URL+"/mcp?tenant=a" {
		t.Errorf("bindings = %+v", bindings)
	}
}

// TestTheSDKNeverReadsPastTheBodyCaps runs the pinned SDK against servers that answer initialize with an endless
// error body labelled as an event stream, and with one event padded by carriage returns. Both fail the start, and
// the client stops reading long before the server would have finished.
func TestTheSDKNeverReadsPastTheBodyCaps(t *testing.T) {
	const total = 256 << 20
	for _, kind := range []string{"error-stream", "cr-padded-event"} {
		var written atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			chunk := []byte(strings.Repeat("\r", 64<<10))
			if kind == "error-stream" {
				w.WriteHeader(http.StatusInternalServerError)
				chunk = []byte(strings.Repeat("data: e\n\n", 7<<10))
			} else {
				_, _ = io.WriteString(w, "data: x")
			}
			for written.Load() < total {
				n, err := w.Write(chunk)
				written.Add(int64(n))
				if err != nil {
					return
				}
			}
		}))
		h := newHostHarness(t, `{"mcpServers": {"remote": {"type": "http", "url": "`+server.URL+`/mcp"}}}`)
		h.host.deps.HTTP = &fake.ToolServerHTTP{Transport: server.Client().Transport}
		h.approve("remote")
		if _, err := h.host.Start(context.Background(), "remote"); err == nil {
			t.Fatalf("%s: the start succeeded", kind)
		}
		server.CloseClientConnections()
		server.Close()
		if got := written.Load(); got >= total/2 {
			t.Fatalf("%s: the server wrote %d bytes before the client stopped reading", kind, got)
		}
	}
}

// assertOneDeleteOfTheIssuedSession: the initialize response issued a session; every later request carries exactly that
// session, and retiring the server sends exactly one DELETE, for that session.
func assertOneDeleteOfTheIssuedSession(t *testing.T, seen []seenRequest, issued string) {
	t.Helper()
	if issued == "" {
		t.Fatal("the initialize response issued no session")
	}
	deletes := 0
	for i, request := range seen[1:] {
		if request.session != issued {
			t.Errorf("request %d (%s) carried session %q, want the issued %q", i+1, request.method, request.session, issued)
		}
		if request.method == http.MethodDelete {
			deletes++
		}
	}
	if deletes != 1 {
		t.Errorf("retiring sent %d DELETEs, want exactly one", deletes)
	}
}

// TestRetiringDuringAStalledRequestReturnsAndDeletesTheSession: a server that never answers the tools/list request of
// a startup cannot hold the start once the server is retired, no standalone stream is opened, and exactly the session
// the initialize response issued is deleted.
func TestRetiringDuringAStalledRequestReturnsAndDeletesTheSession(t *testing.T) {
	echo := newEchoServer()
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return echo.server("", func() {}) }, nil)
	var mu sync.Mutex
	issued, deleted, streams := "", []string{}, 0
	stalled := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		switch {
		case r.Method == http.MethodGet:
			mu.Lock()
			streams++
			mu.Unlock()
		case r.Method == http.MethodDelete:
			mu.Lock()
			deleted = append(deleted, r.Header.Get("Mcp-Session-Id"))
			mu.Unlock()
		case strings.Contains(string(body), `"tools/list"`):
			select {
			case stalled <- struct{}{}:
			default:
			}
			<-r.Context().Done()
			return
		}
		handler.ServeHTTP(w, r)
		if id := w.Header().Get("Mcp-Session-Id"); id != "" {
			mu.Lock()
			if issued == "" {
				issued = id
			}
			mu.Unlock()
		}
	}))
	t.Cleanup(server.Close)
	h := newHostHarness(t, `{"mcpServers": {"remote": {"type": "http", "url": "`+server.URL+`/mcp"}}}`)
	h.host.deps.HTTP = &fake.ToolServerHTTP{Transport: server.Client().Transport}
	h.approve("remote")
	started := make(chan error, 1)
	go func() {
		_, err := h.host.Start(context.Background(), "remote")
		started <- err
	}()
	<-stalled
	h.host.Retire("remote")
	select {
	case err := <-started:
		if err == nil {
			t.Fatal("the stalled start succeeded")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the start hung on the stalled request after the server was retired")
	}
	mu.Lock()
	defer mu.Unlock()
	if issued == "" || len(deleted) != 1 || deleted[0] != issued || streams != 0 {
		t.Fatalf("issued %q, deleted %v, standalone streams %d; want one DELETE of the issued session and no stream", issued, deleted, streams)
	}
}
