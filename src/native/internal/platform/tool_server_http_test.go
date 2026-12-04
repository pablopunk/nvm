package platform

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// recordedToolServerRequest is what a test tool server saw: the method, path, query and the lent headers.
type recordedToolServerRequest struct {
	method, path, query, authorization, session, lastEventID string
}

type recordingToolServer struct {
	mu       sync.Mutex
	requests []recordedToolServerRequest
}

func (s *recordingToolServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, recordedToolServerRequest{
		method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, authorization: r.Header.Get("Authorization"),
		session: r.Header.Get("Mcp-Session-Id"), lastEventID: r.Header.Get("Last-Event-ID"),
	})
	s.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (s *recordingToolServer) seen() []recordedToolServerRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recordedToolServerRequest(nil), s.requests...)
}

func boundTestClient(t *testing.T, server *httptest.Server, rawTarget string) *http.Client {
	t.Helper()
	target, err := CanonicalToolServerTarget(rawTarget)
	if err != nil {
		t.Fatal(err)
	}
	return BindToolServerClient(server.Client().Transport, ToolServerBinding{
		Target:  target,
		Headers: map[string]string{"Authorization": "Bearer test-credential"},
	})
}

func sendToolServerRequest(client *http.Client, method, target string, header http.Header) error {
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, target, body)
	if err != nil {
		return err
	}
	for name, values := range header {
		req.Header[name] = values
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

// TestBoundClientLendsCredentialsAndSessionOnlyToTheExactTarget covers the POST of a message, the GET stream, its
// reconnect with Last-Event-ID and the session DELETE: each one to the approved target carries the credential, and the
// same requests to the same origin with another path or query are refused before they reach the server.
func TestBoundClientLendsCredentialsAndSessionOnlyToTheExactTarget(t *testing.T) {
	recorder := &recordingToolServer{}
	server := httptest.NewServer(recorder)
	t.Cleanup(server.Close)
	approved := server.URL + "/mcp?tenant=a"
	client := boundTestClient(t, server, approved)
	session := http.Header{"Mcp-Session-Id": {"session-1"}}
	reconnect := http.Header{"Mcp-Session-Id": {"session-1"}, "Last-Event-Id": {"event-7"}}
	steps := []struct {
		method string
		header http.Header
	}{
		{http.MethodPost, nil}, {http.MethodPost, session}, {http.MethodGet, session},
		{http.MethodGet, reconnect}, {http.MethodDelete, session},
	}
	for _, step := range steps {
		if err := sendToolServerRequest(client, step.method, approved, step.header); err != nil {
			t.Fatalf("%s to the approved target: %v", step.method, err)
		}
	}
	for _, other := range []string{server.URL + "/other?tenant=a", server.URL + "/mcp?tenant=b", server.URL + "/mcp"} {
		for _, step := range steps {
			err := sendToolServerRequest(client, step.method, other, step.header)
			if !errors.Is(err, ErrToolServerTargetMismatch) {
				t.Fatalf("%s to %s = %v, want ErrToolServerTargetMismatch", step.method, other, err)
			}
		}
	}
	seen := recorder.seen()
	if len(seen) != len(steps) {
		t.Fatalf("server saw %d requests, want only the %d to the approved target: %+v", len(seen), len(steps), seen)
	}
	for i, request := range seen {
		if request.path != "/mcp" || request.query != "tenant=a" || request.authorization != "Bearer test-credential" {
			t.Errorf("request %d = %+v, want the approved target with the credential", i, request)
		}
	}
	if seen[3].lastEventID != "event-7" || seen[4].method != http.MethodDelete || seen[4].session != "session-1" {
		t.Errorf("reconnect and DELETE = %+v, %+v", seen[3], seen[4])
	}
}

func TestBoundClientRefusesRedirects(t *testing.T) {
	recorder := &recordingToolServer{}
	elsewhere := httptest.NewServer(recorder)
	t.Cleanup(elsewhere.Close)
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+"/mcp", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirecting.Close)
	client := boundTestClient(t, redirecting, redirecting.URL+"/mcp")
	if err := sendToolServerRequest(client, http.MethodPost, redirecting.URL+"/mcp", nil); !errors.Is(err, ErrToolServerRedirect) {
		t.Fatalf("POST = %v, want ErrToolServerRedirect", err)
	}
	if len(recorder.seen()) != 0 {
		t.Fatal("the redirect target received a request")
	}
}

func TestBoundClientCapsBodiesAndEventsBeforeDecoding(t *testing.T) {
	oversizedJSON := strings.Repeat("a", MaxToolServerBodyBytes+1)
	oversizedEvent := "data: " + strings.Repeat("b", MaxToolServerEventBytes) + "\n\n"
	smallEvents := strings.Repeat("data: "+strings.Repeat("c", 1024)+"\n\n", 5000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("kind") {
		case "json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, oversizedJSON)
		case "event":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, oversizedEvent)
		default:
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, smallEvents)
		}
	}))
	t.Cleanup(server.Close)
	for kind, want := range map[string]error{"json": ErrToolServerBodyTooLarge, "event": ErrToolServerBodyTooLarge, "events": nil} {
		target := server.URL + "/mcp?kind=" + kind
		err := sendToolServerRequest(boundTestClient(t, server, target), http.MethodGet, target, nil)
		if !errors.Is(err, want) && !(want == nil && err == nil) {
			t.Errorf("%s body: %v, want %v", kind, err, want)
		}
	}
}

// TestLineFrameLimitedReaderStopsAnOversizedLine: the terminating newline counts toward its frame.
func TestLineFrameLimitedReaderStopsAnOversizedLine(t *testing.T) {
	small := strings.Repeat("x", 10) + "\n"
	reader := LineFrameLimitedReader(io.NopCloser(strings.NewReader(small+small+strings.Repeat("y", 11)+"\n")), 11)
	data, err := io.ReadAll(reader)
	if !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("ReadAll = %v, want ErrFrameTooLarge", err)
	}
	if string(data) != small+small+strings.Repeat("y", 11) {
		t.Fatalf("read %q before the limit", data)
	}
	if _, err := reader.Read(make([]byte, 4)); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("read after overflow = %v", err)
	}
}

func TestStderrRingKeepsTheTail(t *testing.T) {
	ring := NewStderrRing(4)
	_, _ = ring.Write([]byte("abc"))
	_, _ = ring.Write([]byte("defg"))
	if got := string(ring.Tail()); got != "defg" {
		t.Fatalf("Tail = %q, want defg", got)
	}
}

// TestBoundClientCountsCarriageReturnsAndCapsErrorStreams: carriage returns count toward an event, and an error
// response labelled as an event stream is capped as a whole body, since a client reads it to its end.
func TestBoundClientCountsCarriageReturnsAndCapsErrorStreams(t *testing.T) {
	crPadded := "data: x" + strings.Repeat("\r", MaxToolServerEventBytes) + "\n\n"
	crlfEvents := strings.Repeat("data: "+strings.Repeat("c", 1024)+"\r\n\r\n", 5000)
	errorStream := strings.Repeat("data: e\n\n", (MaxToolServerBodyBytes/9)+10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		switch r.URL.Query().Get("kind") {
		case "cr":
			_, _ = io.WriteString(w, crPadded)
		case "crlf":
			_, _ = io.WriteString(w, crlfEvents)
		default:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, errorStream)
		}
	}))
	t.Cleanup(server.Close)
	for kind, want := range map[string]error{"cr": ErrToolServerBodyTooLarge, "crlf": nil, "error": ErrToolServerBodyTooLarge} {
		target := server.URL + "/mcp?kind=" + kind
		err := sendToolServerRequest(boundTestClient(t, server, target), http.MethodGet, target, nil)
		if !errors.Is(err, want) && !(want == nil && err == nil) {
			t.Errorf("%s: %v, want %v", kind, err, want)
		}
	}
}

// TestBoundClientSendsTheCanonicalRequestAndAsksAdmission: a Host override is dropped, the query is sent in its
// canonical order, and a refused admission stops the request before it leaves.
func TestBoundClientSendsTheCanonicalRequestAndAsksAdmission(t *testing.T) {
	seen := make(chan [2]string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- [2]string{r.Host, r.URL.RawQuery}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	target, err := CanonicalToolServerTarget(server.URL + "/mcp?b=2&a=1")
	if err != nil {
		t.Fatal(err)
	}
	admitted := true
	client := BindToolServerClient(server.Client().Transport, ToolServerBinding{Target: target, Admit: func(string) (RequestScope, error) {
		if !admitted {
			return RequestScope{}, ErrToolServerTargetMismatch
		}
		return RequestScope{}, nil
	}})
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/mcp?b=2&a=1", nil)
	req.Host = "evil.example"
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got := <-seen; got[0] != strings.TrimPrefix(server.URL, "http://") || got[1] != "a=1&b=2" {
		t.Fatalf("server saw host %q and query %q", got[0], got[1])
	}
	admitted = false
	if err := sendToolServerRequest(client, http.MethodPost, server.URL+"/mcp?a=1&b=2", nil); !errors.Is(err, ErrToolServerTargetMismatch) {
		t.Fatalf("refused admission = %v", err)
	}
}

// TestARequestScopeEndsAdmittedRequests: Abort cancels a request stalled before its headers and one reading its body;
// UntilHeaders cancels only the wait for headers, never a stream that already started.
func TestARequestScopeEndsAdmittedRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("kind") == "stream" {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
		}
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	scoped := func(kind string, scope RequestScope) (*http.Client, string) {
		target, err := CanonicalToolServerTarget(server.URL + "/mcp?kind=" + kind)
		if err != nil {
			t.Fatal(err)
		}
		return BindToolServerClient(server.Client().Transport, ToolServerBinding{Target: target, Admit: func(string) (RequestScope, error) { return scope, nil }}), target.URL
	}
	for _, field := range []string{"abort", "until-headers"} {
		ended := make(chan struct{})
		scope := RequestScope{Abort: ended}
		if field == "until-headers" {
			scope = RequestScope{UntilHeaders: ended}
		}
		client, url := scoped("stall", scope)
		result := make(chan error, 1)
		go func() { result <- sendToolServerRequest(client, http.MethodGet, url, nil) }()
		close(ended)
		if err := <-result; err == nil {
			t.Fatalf("%s: a stalled request survived its scope", field)
		}
	}
	untilHeaders := make(chan struct{})
	client, url := scoped("stream", RequestScope{UntilHeaders: untilHeaders})
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	close(untilHeaders)
	abortRead := make(chan error, 1)
	go func() { _, err := resp.Body.Read(make([]byte, 1)); abortRead <- err }()
	select {
	case err := <-abortRead:
		t.Fatalf("a started stream ended with the startup: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	_ = resp.Body.Close()
	<-abortRead
}

// TestAdmissionLendsHeadersToOneRequestAtTheTargetOnly: headers the admission returns reach the exact target with that
// request and override a binding header of the same name; a request to another target is refused before admission, so
// it never asks for them.
func TestAdmissionLendsHeadersToOneRequestAtTheTargetOnly(t *testing.T) {
	recorder := &recordingToolServer{}
	server := httptest.NewServer(recorder)
	t.Cleanup(server.Close)
	target, err := CanonicalToolServerTarget(server.URL + "/mcp")
	if err != nil {
		t.Fatal(err)
	}
	admissions := 0
	client := BindToolServerClient(server.Client().Transport, ToolServerBinding{
		Target: target, Headers: map[string]string{"Authorization": "Bearer static"},
		Admit: func(string) (RequestScope, error) {
			admissions++
			return RequestScope{Headers: map[string]string{"Authorization": "Bearer lent-" + strings.Repeat("x", admissions)}}, nil
		},
	})
	if err := sendToolServerRequest(client, http.MethodPost, server.URL+"/mcp", nil); err != nil {
		t.Fatal(err)
	}
	if err := sendToolServerRequest(client, http.MethodPost, server.URL+"/other", nil); !errors.Is(err, ErrToolServerTargetMismatch) {
		t.Fatalf("another target = %v", err)
	}
	if seen := recorder.seen(); len(seen) != 1 || seen[0].authorization != "Bearer lent-x" || admissions != 1 {
		t.Fatalf("seen = %+v after %d admissions; want one request with the lent header", seen, admissions)
	}
}
