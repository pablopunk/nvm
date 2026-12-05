package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// MaxToolServerBodyBytes caps one JSON response body from a tool server, and MaxToolServerEventBytes caps one event of
// a server-sent event stream. Both are enforced before the bytes reach a decoder.
const (
	MaxToolServerBodyBytes  = 4 << 20
	MaxToolServerEventBytes = 4 << 20
)

// Errors of the tool server HTTP port.
var (
	ErrToolServerTargetMismatch = errors.New("request is not to the approved tool server endpoint")
	ErrToolServerRedirect       = errors.New("tool servers may not redirect")
	ErrToolServerAddressClass   = errors.New("tool server address is not of the approved kind")
	ErrToolServerBodyTooLarge   = errors.New("tool server response is too large")
)

// ToolServerBinding is what one approved HTTP tool server may receive: its exact target and the headers lent to it,
// such as a resolved credential. Admit, when set, runs before every request with its method; an error stops the
// request before any header is lent, which is how a retired server stops sending its credential while still closing
// its session. The scope it returns ends the admitted request: Abort at any time, UntilHeaders only until the
// response headers arrive.
type ToolServerBinding struct {
	Target  ToolServerTarget
	Headers map[string]string
	Admit   func(method string) (RequestScope, error)
	// Answered, when set, hears every answer the server gives, before the caller reads it: the status, its
	// WWW-Authenticate values and the Authorization header the request carried, so the host can tell which lent
	// credential the server accepted or refused.
	Answered func(answer ToolServerAnswer)
}

// ToolServerAnswer is what Answered hears about one response.
type ToolServerAnswer struct {
	Status        int
	Challenges    []string
	Authorization string
}

// RequestScope is what may end one admitted request and what it lends besides the binding's headers. A closed Abort
// cancels it, even mid-body; a closed UntilHeaders cancels it only while it waits for the response headers, such as a
// startup that was cancelled. Nil channels never close. Headers are lent to this one request only, after the target
// check, such as an access token that refreshes while the binding lives.
type RequestScope struct {
	Abort        <-chan struct{}
	UntilHeaders <-chan struct{}
	Headers      map[string]string
}

// ToolServerHTTP is the intent "talk to one approved tool server over HTTP". It is separate from HTTP (the backend)
// and PublicHTTP (link previews) and shares neither's transport. Its connections are direct, never through a system
// or environment proxy, so the address each socket connects to is checked against the approved class at dial time.
// The client sends only to the exact target: a request to any other URL, even the same origin with another path or
// query, is refused before it leaves, so credentials and the session header never reach it. Redirects are refused,
// and response bodies and stream events are capped.
type ToolServerHTTP interface {
	Client(binding ToolServerBinding) *http.Client
}

// BindToolServerClient wraps base in the target, header, redirect and size rules every ToolServerHTTP client follows.
// The real port passes its direct dialer; fakes pass an in-memory round tripper.
func BindToolServerClient(base http.RoundTripper, binding ToolServerBinding) *http.Client {
	return &http.Client{
		Transport:     boundToolServerTransport{base: base, binding: binding},
		CheckRedirect: refuseToolServerRedirect,
	}
}

func refuseToolServerRedirect(*http.Request, []*http.Request) error {
	return ErrToolServerRedirect
}

type boundToolServerTransport struct {
	base    http.RoundTripper
	binding ToolServerBinding
}

func (t boundToolServerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !t.binding.Target.Matches(req.URL) {
		closeRequestBody(req)
		return nil, fmt.Errorf("%w: %s", ErrToolServerTargetMismatch, req.Method)
	}
	scope := RequestScope{}
	if t.binding.Admit != nil {
		admitted, err := t.binding.Admit(req.Method)
		if err != nil {
			closeRequestBody(req)
			return nil, err
		}
		scope = admitted
	}
	ctx, cancel := context.WithCancel(req.Context())
	lent, err := canonicalToolServerRequest(ctx, req, t.binding.Target)
	if err != nil {
		cancel()
		closeRequestBody(req)
		return nil, err
	}
	for name, value := range t.binding.Headers {
		lent.Header.Set(name, value)
	}
	for name, value := range scope.Headers {
		lent.Header.Set(name, value)
	}
	headersArrived, watching := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watching)
		endRequestWithScope(ctx, cancel, scope, headersArrived)
	}()
	resp, err := t.base.RoundTrip(lent)
	tellWatcherHeadersArrived(headersArrived, watching)
	if err != nil {
		cancel()
		return nil, err
	}
	if t.binding.Answered != nil {
		t.binding.Answered(ToolServerAnswer{
			Status: resp.StatusCode, Challenges: resp.Header.Values("WWW-Authenticate"), Authorization: lent.Header.Get("Authorization"),
		})
	}
	if !isSuccessful(resp) {
		defer cancel()
		return bufferedErrorResponse(resp)
	}
	resp.Body = cancelOnClose{ReadCloser: capToolServerBody(resp), cancel: cancel}
	return resp, nil
}

// tellWatcherHeadersArrived returns only once the scope's watcher has taken the news, or has stopped watching, so a
// caller that ends UntilHeaders as soon as RoundTrip returns can never be mistaken for one that ended it before.
func tellWatcherHeadersArrived(headersArrived chan<- struct{}, watching <-chan struct{}) {
	select {
	case headersArrived <- struct{}{}:
	case <-watching:
	}
}

// endRequestWithScope cancels the request when its scope ends it, and returns once the request is done.
func endRequestWithScope(ctx context.Context, cancel context.CancelFunc, scope RequestScope, headersArrived <-chan struct{}) {
	untilHeaders := scope.UntilHeaders
	for {
		select {
		case <-ctx.Done():
			return
		case <-scope.Abort:
			cancel()
			return
		case <-untilHeaders:
			cancel()
			return
		case <-headersArrived:
			headersArrived, untilHeaders = nil, nil
		}
	}
}

// cancelOnClose ends the request's context when its body is closed.
type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b cancelOnClose) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func closeRequestBody(req *http.Request) {
	if req.Body != nil {
		_ = req.Body.Close()
	}
}

// canonicalToolServerRequest is req sent to exactly the validated target: its canonical URL, and the Host header that
// URL implies rather than any override.
func canonicalToolServerRequest(ctx context.Context, req *http.Request, target ToolServerTarget) (*http.Request, error) {
	canonical, err := url.Parse(target.URL)
	if err != nil {
		return nil, err
	}
	lent := req.Clone(ctx)
	lent.URL = canonical
	lent.Host = ""
	return lent, nil
}

func isSuccessful(resp *http.Response) bool {
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// bufferedErrorResponse reads a whole error response, whatever its content type says, and refuses it when it is
// larger than MaxToolServerBodyBytes, so the client never sees an oversized error body.
func bufferedErrorResponse(resp *http.Response) (*http.Response, error) {
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxToolServerBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MaxToolServerBodyBytes {
		return nil, ErrToolServerBodyTooLarge
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	return resp, nil
}

// capToolServerBody caps each event of a successful event stream and the whole body of anything else.
func capToolServerBody(resp *http.Response) *cappedBody {
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return &cappedBody{body: resp.Body, limit: MaxToolServerEventBytes, perEvent: true}
	}
	return &cappedBody{body: resp.Body, limit: MaxToolServerBodyBytes}
}
