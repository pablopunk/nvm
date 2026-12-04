package platform

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// rawGet sends a GET for target to the receiver's address with the given Host header, without any client rewriting.
func rawGet(t *testing.T, addr, target, host string) int {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", target, host)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// TestLoopbackRedirectWaitsForItsOwnRedirectOnly: the receiver listens on 127.0.0.1 and answers only GET on its exact
// escaped path with its own Host. A redirect with another state is refused without ending the wait; the one that
// belongs ends it, and any later one is refused.
func TestLoopbackRedirectWaitsForItsOwnRedirectOnly(t *testing.T) {
	receiver, err := ListenLoopbackRedirect("/oauth/callback", func(query url.Values) bool { return query.Get("state") == "expected" })
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	parsed, _ := url.Parse(receiver.URI())
	if parsed.Hostname() != "127.0.0.1" || parsed.Path != "/oauth/callback" {
		t.Fatalf("URI = %q", receiver.URI())
	}
	addr := parsed.Host
	for _, c := range []struct{ target, host string }{
		{"/", addr}, {"/oauth", addr}, {"/oauth/callback/extra", addr}, {"/oauth%2Fcallback", addr}, {"/oauth/%63allback", addr},
		{"/oauth/callback", "evil.example"}, {"/oauth/callback", "localhost:1"},
	} {
		if status := rawGet(t, addr, c.target+"?state=expected&code=c", c.host); status != http.StatusNotFound {
			t.Errorf("%s with Host %s answered %d", c.target, c.host, status)
		}
	}
	if status := rawGet(t, addr, "/oauth/callback?state=forged&code=c", addr); status != http.StatusBadRequest {
		t.Fatalf("a forged state answered %d", status)
	}
	if status := rawGet(t, addr, "/oauth/callback?state=expected&code=good", addr); status != http.StatusOK {
		t.Fatalf("the right redirect answered %d", status)
	}
	if status := rawGet(t, addr, "/oauth/callback?state=expected&code=late", addr); status != http.StatusGone {
		t.Fatalf("a later redirect answered %d", status)
	}
	query, err := receiver.Wait(context.Background())
	if err != nil || query.Get("code") != "good" {
		t.Fatalf("Wait = %v, %v; want the redirect that belongs", query, err)
	}
}

// TestSignInPolicyAllowsHTTPSAndKeepsEndpointsOnTheServersNetwork: endpoints must use https unless plain loopback http
// is an explicit capability, and a server cannot point at a network it is not on; the sign-in client refuses before
// sending.
func TestSignInPolicyAllowsHTTPSAndKeepsEndpointsOnTheServersNetwork(t *testing.T) {
	for _, c := range []struct {
		endpoint string
		policy   SignInPolicy
		want     error
	}{
		{"https://auth.example.com/token", SignInPolicy{ServerClass: AddressPublic}, nil},
		{"https://auth.example.com/token", SignInPolicy{ServerClass: AddressLoopback}, nil},
		{"http://127.0.0.1:9/token", SignInPolicy{ServerClass: AddressLoopback}, ErrToolServerSignInScheme},
		{"http://127.0.0.1:9/token", SignInPolicy{ServerClass: AddressLoopback, PlaintextLoopback: true}, nil},
		{"http://127.0.0.1:9/token", SignInPolicy{ServerClass: AddressPublic, PlaintextLoopback: true}, ErrToolServerSignInClass},
		{"https://10.0.0.5/token", SignInPolicy{ServerClass: AddressPublic}, ErrToolServerSignInClass},
		{"http://auth.example.com/token", SignInPolicy{ServerClass: AddressPublic, PlaintextLoopback: true}, ErrToolServerSignInScheme},
	} {
		if err := c.policy.Check(c.endpoint); !errors.Is(err, c.want) && !(err == nil && c.want == nil) {
			t.Errorf("%s under %+v = %v; want %v", c.endpoint, c.policy, err, c.want)
		}
	}
	client := ToolServerSignInClient(nil, SignInPolicy{ServerClass: AddressPublic, PlaintextLoopback: true})
	if _, err := client.Get("http://127.0.0.1:1/token"); !errors.Is(err, ErrToolServerSignInClass) {
		t.Fatalf("a loopback endpoint for a public server = %v", err)
	}
}

// TestLoopbackSignInFollowerEndsWithTheSignIn: the automation browser loads only pages on this computer and gives up
// as soon as the sign-in's context ends, even while the page holds its answer open.
func TestLoopbackSignInFollowerEndsWithTheSignIn(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	if err := (LoopbackSignInFollower{}).OpenSignInPage(context.Background(), "https://auth.example.com/authorize"); err == nil {
		t.Fatal("the automation browser loaded a page off this computer")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- (LoopbackSignInFollower{}).OpenSignInPage(ctx, server.URL+"/authorize") }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "could not load") {
			t.Fatalf("cancelled follow = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the automation browser outlived the sign-in")
	}
}
