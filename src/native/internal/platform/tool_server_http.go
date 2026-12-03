package platform

import (
	"bytes"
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
// its session.
type ToolServerBinding struct {
	Target  ToolServerTarget
	Headers map[string]string
	Admit   func(method string) error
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
	if t.binding.Admit != nil {
		if err := t.binding.Admit(req.Method); err != nil {
			closeRequestBody(req)
			return nil, err
		}
	}
	lent, err := canonicalToolServerRequest(req, t.binding.Target)
	if err != nil {
		closeRequestBody(req)
		return nil, err
	}
	for name, value := range t.binding.Headers {
		lent.Header.Set(name, value)
	}
	resp, err := t.base.RoundTrip(lent)
	if err != nil {
		return nil, err
	}
	if !isSuccessful(resp) {
		return bufferedErrorResponse(resp)
	}
	resp.Body = capToolServerBody(resp)
	return resp, nil
}

func closeRequestBody(req *http.Request) {
	if req.Body != nil {
		_ = req.Body.Close()
	}
}

// canonicalToolServerRequest is req sent to exactly the validated target: its canonical URL, and the Host header that
// URL implies rather than any override.
func canonicalToolServerRequest(req *http.Request, target ToolServerTarget) (*http.Request, error) {
	canonical, err := url.Parse(target.URL)
	if err != nil {
		return nil, err
	}
	lent := req.Clone(req.Context())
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
