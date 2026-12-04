package platform

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestLoopbackRedirectAnswersOnlyItsExactPathOnce: the receiver listens on 127.0.0.1, ignores every other path and
// method, takes the first answer with its verdict, and refuses any later one.
func TestLoopbackRedirectAnswersOnlyItsExactPathOnce(t *testing.T) {
	receiver, err := ListenLoopbackRedirect("/oauth/callback", func(query url.Values) error {
		if query.Get("state") != "expected" {
			return errors.New("state")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	if !strings.HasPrefix(receiver.URI(), "http://127.0.0.1:") || !strings.HasSuffix(receiver.URI(), "/oauth/callback") {
		t.Fatalf("URI = %q", receiver.URI())
	}
	base := strings.TrimSuffix(receiver.URI(), "/oauth/callback")
	for _, path := range []string{"/", "/oauth", "/oauth/callback/extra", "/callback"} {
		resp, err := http.Get(base + path + "?state=expected&code=c")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("path %q answered %d", path, resp.StatusCode)
		}
	}
	if resp, err := http.Post(receiver.URI()+"?state=expected&code=c", "text/plain", nil); err == nil {
		_ = resp.Body.Close()
	}
	first, _ := http.Get(receiver.URI() + "?state=forged&code=c")
	_ = first.Body.Close()
	second, _ := http.Get(receiver.URI() + "?state=expected&code=c")
	_ = second.Body.Close()
	query, err := receiver.Wait(context.Background())
	if err == nil || query.Get("state") != "forged" || first.StatusCode != http.StatusBadRequest || second.StatusCode != http.StatusGone {
		t.Fatalf("Wait = %v, %v; statuses %d then %d", query, err, first.StatusCode, second.StatusCode)
	}
}

// TestSignInEndpointsStayOnTheServersNetwork: a public server cannot point the host's sign-in requests at the user's own
// network or computer, and the sign-in client refuses such a request before it leaves.
func TestSignInEndpointsStayOnTheServersNetwork(t *testing.T) {
	for _, c := range []struct {
		endpoint, server AddressClass
		allowed          bool
	}{
		{AddressPublic, AddressPublic, true}, {AddressPublic, AddressLoopback, true}, {AddressLoopback, AddressLoopback, true},
		{AddressLoopback, AddressPublic, false}, {AddressPrivate, AddressPublic, false}, {AddressPrivate, AddressLoopback, false},
	} {
		if got := SignInEndpointAllowed(c.endpoint, c.server); got != c.allowed {
			t.Errorf("endpoint %s for server %s = %v", c.endpoint, c.server, got)
		}
	}
	client := ToolServerSignInClient(nil, AddressPublic)
	if _, err := client.Get("http://127.0.0.1:1/token"); !errors.Is(err, ErrToolServerSignInClass) {
		t.Fatalf("a loopback endpoint for a public server = %v", err)
	}
}
