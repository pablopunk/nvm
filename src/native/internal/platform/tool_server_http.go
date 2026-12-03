package platform

import (
	"errors"
	"fmt"
	"net/http"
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
// such as a resolved credential.
type ToolServerBinding struct {
	Target  ToolServerTarget
	Headers map[string]string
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
	lent := req.Clone(req.Context())
	for name, value := range t.binding.Headers {
		lent.Header.Set(name, value)
	}
	resp, err := t.base.RoundTrip(lent)
	if err != nil {
		return nil, err
	}
	resp.Body = capToolServerBody(resp)
	return resp, nil
}

func closeRequestBody(req *http.Request) {
	if req.Body != nil {
		_ = req.Body.Close()
	}
}

func capToolServerBody(resp *http.Response) *cappedBody {
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return &cappedBody{body: resp.Body, limit: MaxToolServerEventBytes, perEvent: true}
	}
	return &cappedBody{body: resp.Body, limit: MaxToolServerBodyBytes}
}
