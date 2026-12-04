package platform

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

// ErrLoopbackRedirectClosed means the redirect receiver was closed before the browser came back.
var ErrLoopbackRedirectClosed = errors.New("stopped waiting for the browser")

// LoopbackRedirect receives one browser redirect for a native app's sign-in (RFC 8252 section 7.3): a listener on
// 127.0.0.1, on a port the system picks, that answers only its exact path with GET and takes only the first answer.
// Every other path is not found and changes nothing.
type LoopbackRedirect struct {
	listener net.Listener
	server   *http.Server
	path     string
	accept   func(url.Values) error
	answers  chan loopbackAnswer
}

type loopbackAnswer struct {
	query url.Values
	err   error
}

// ListenLoopbackRedirect starts the receiver. accept judges the query of the redirect, such as its state; the browser is
// told whether it succeeded, and Wait returns the query with accept's verdict.
func ListenLoopbackRedirect(path string, accept func(url.Values) error) (*LoopbackRedirect, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("cannot wait for the browser: %w", err)
	}
	r := &LoopbackRedirect{listener: listener, path: path, accept: accept, answers: make(chan loopbackAnswer, 1)}
	r.server = &http.Server{Handler: http.HandlerFunc(r.serve), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = r.server.Serve(listener) }()
	return r, nil
}

// URI is the exact redirect URI to register and send.
func (r *LoopbackRedirect) URI() string {
	return "http://" + r.listener.Addr().String() + r.path
}

func (r *LoopbackRedirect) serve(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path != r.path || req.Method != http.MethodGet {
		http.NotFound(w, req)
		return
	}
	answer := loopbackAnswer{query: req.URL.Query()}
	answer.err = r.accept(answer.query)
	select {
	case r.answers <- answer:
	default:
		http.Error(w, "This sign-in already finished.", http.StatusGone)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if answer.err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("Nevermind could not finish signing in. You can close this tab."))
		return
	}
	_, _ = w.Write([]byte("Signed in to Nevermind. You can close this tab."))
}

// Wait returns the first redirect's query and accept's verdict, or an error when ctx ends first.
func (r *LoopbackRedirect) Wait(ctx context.Context) (url.Values, error) {
	select {
	case answer := <-r.answers:
		return answer.query, answer.err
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
