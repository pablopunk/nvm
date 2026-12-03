package real

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestToolServerDialRefusesAnAddressOutsideTheApprovedClass(t *testing.T) {
	cases := []struct {
		class   platform.AddressClass
		address string
		allowed bool
	}{
		{platform.AddressPublic, "93.184.216.34:443", true},
		{platform.AddressPublic, "127.0.0.1:443", false},
		{platform.AddressPublic, "10.0.0.5:443", false},
		{platform.AddressPublic, "[::ffff:192.168.0.1]:443", false},
		{platform.AddressLoopback, "127.0.0.1:3000", true},
		{platform.AddressLoopback, "10.0.0.5:3000", false},
		{platform.AddressPrivate, "10.0.0.5:443", true},
		{platform.AddressPrivate, "93.184.216.34:443", false},
	}
	for _, c := range cases {
		err := refuseDialOutside(c.class)("tcp", c.address, nil)
		if c.allowed != (err == nil) || (!c.allowed && !errors.Is(err, platform.ErrToolServerAddressClass)) {
			t.Errorf("%s approved, dial %s = %v", c.class, c.address, err)
		}
	}
}

// TestToolServerClientRefusesAPublicTargetThatResolvesToLoopback: a target approved as public whose address turns
// out to be loopback is refused at dial, so the loopback server never sees the request or its credential.
func TestToolServerClientRefusesAPublicTargetThatResolvesToLoopback(t *testing.T) {
	served := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served <- struct{}{} }))
	t.Cleanup(server.Close)
	target, err := platform.CanonicalToolServerTarget(server.URL + "/mcp")
	if err != nil {
		t.Fatal(err)
	}
	target.Class = platform.AddressPublic
	client := NewToolServerHTTP().Client(platform.ToolServerBinding{Target: target, Headers: map[string]string{"Authorization": "Bearer x"}})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("the client reached a loopback server approved as public")
	}
	if !errors.Is(err, platform.ErrToolServerAddressClass) {
		t.Fatalf("Do = %v, want ErrToolServerAddressClass", err)
	}
	select {
	case <-served:
		t.Fatal("the loopback server received a request")
	default:
	}
}

// TestToolServerClientIgnoresProxySettings: a proxy would hide the real destination from the dial check, so the
// client connects directly even when the environment names one.
func TestToolServerClientIgnoresProxySettings(t *testing.T) {
	proxied := make(chan struct{}, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { proxied <- struct{}{} }))
	t.Cleanup(proxy.Close)
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(direct.Close)
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY"} {
		t.Setenv(name, proxy.URL)
	}
	target, err := platform.CanonicalToolServerTarget(direct.URL + "/mcp")
	if err != nil {
		t.Fatal(err)
	}
	client := NewToolServerHTTP().Client(platform.ToolServerBinding{Target: target})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, direct.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want the direct server's 204", resp.StatusCode)
	}
	select {
	case <-proxied:
		t.Fatal("the request went through the proxy")
	default:
	}
}
