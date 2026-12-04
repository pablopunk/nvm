package platform

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"
)

// ErrLoopbackRedirectClosed means the redirect receiver was closed before the browser came back.
var ErrLoopbackRedirectClosed = errors.New("stopped waiting for the browser")

// LoopbackRedirect receives one browser redirect for a native app's sign-in (RFC 8252 section 7.3): a listener on
// 127.0.0.1, on a port the system picks, that answers only GET on its exact escaped path with its own Host, and only a
// redirect that belongs to its sign-in (such as one with the right state). Anything else is refused and changes nothing,
// so a stray or forged request never ends the wait.
type LoopbackRedirect struct {
	listener net.Listener
	server   *http.Server
	path     string
	belongs  func(url.Values) bool
	answers  chan url.Values
}

// ListenLoopbackRedirect starts the receiver. belongs tells a redirect of this sign-in from any other; Wait returns the
// query of the first one that belongs.
func ListenLoopbackRedirect(path string, belongs func(url.Values) bool) (*LoopbackRedirect, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, errors.New("cannot wait for the browser")
	}
	r := &LoopbackRedirect{listener: listener, path: path, belongs: belongs, answers: make(chan url.Values, 1)}
	r.server = &http.Server{Handler: http.HandlerFunc(r.serve), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = r.server.Serve(listener) }()
	return r, nil
}

// URI is the exact redirect URI to register and send.
func (r *LoopbackRedirect) URI() string {
	return "http://" + r.listener.Addr().String() + r.path
}

func (r *LoopbackRedirect) serve(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet || req.URL.EscapedPath() != r.path || req.Host != r.listener.Addr().String() {
		http.NotFound(w, req)
		return
	}
	query := req.URL.Query()
	if !r.belongs(query) {
		http.Error(w, "This is not the sign-in Nevermind is waiting for.", http.StatusBadRequest)
		return
	}
	select {
	case r.answers <- query:
	default:
		http.Error(w, "This sign-in already finished.", http.StatusGone)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Nevermind got the answer of your sign-in. You can close this tab."))
}

// Wait returns the query of the first redirect that belongs to the sign-in, or an error when ctx ends first.
func (r *LoopbackRedirect) Wait(ctx context.Context) (url.Values, error) {
	select {
	case query := <-r.answers:
		return query, nil
	case <-ctx.Done():
		return nil, errors.Join(ErrLoopbackRedirectClosed, ctx.Err())
	}
}

// Close stops the listener.
func (r *LoopbackRedirect) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = r.server.Shutdown(ctx)
}
