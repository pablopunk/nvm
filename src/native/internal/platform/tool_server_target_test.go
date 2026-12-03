package platform

import (
	"errors"
	"net/netip"
	"net/url"
	"testing"
)

func TestCanonicalToolServerTargetNormalizesTheExactTarget(t *testing.T) {
	cases := map[string]ToolServerTarget{
		"https://MCP.Linear.app/mcp":          {URL: "https://mcp.linear.app/mcp", Class: AddressPublic},
		"https://mcp.linear.app:443/mcp":      {URL: "https://mcp.linear.app/mcp", Class: AddressPublic},
		"https://mcp.example.com:8443":        {URL: "https://mcp.example.com:8443/", Class: AddressPublic},
		"https://mcp.example.com/m?b=2&a=1":   {URL: "https://mcp.example.com/m?a=1&b=2", Class: AddressPublic},
		"http://127.0.0.1:3000/mcp":           {URL: "http://127.0.0.1:3000/mcp", Class: AddressLoopback},
		"http://localhost:3000/mcp":           {URL: "http://localhost:3000/mcp", Class: AddressLoopback},
		"http://[::1]:3000/mcp":               {URL: "http://[::1]:3000/mcp", Class: AddressLoopback},
		"https://192.168.1.4/mcp":             {URL: "https://192.168.1.4/mcp", Class: AddressPrivate},
		"https://[::ffff:10.0.0.1]:9000/tool": {URL: "https://10.0.0.1:9000/tool", Class: AddressPrivate},
	}
	for raw, want := range cases {
		got, err := CanonicalToolServerTarget(raw)
		if err != nil || got != want {
			t.Errorf("CanonicalToolServerTarget(%q) = %+v, %v; want %+v", raw, got, err, want)
		}
	}
}

func TestCanonicalToolServerTargetRefusesAmbiguousOrCredentialBearingURLs(t *testing.T) {
	refused := []string{
		"https://user:pass@mcp.example.com/mcp",
		"https://token@mcp.example.com/mcp",
		"https://mcp.example.com/mcp#frag",
		"https://mcp.example.com/mcp#",
		"https://mcp.example.com/a/../mcp",
		"https://mcp.example.com/./mcp",
		"https://mcp.example.com//mcp",
		"https://mcp.example.com/a%2Fb",
		"https://mcp.example.com/a%5cb",
		"https://mcp.example.com/%2e%2e/mcp",
		"https://mcp.example.com/a\\b",
		"https://mcp.example.com/mcp?api_key=x",
		"https://mcp.example.com/mcp?access_token=x",
		"https://mcp.example.com/mcp?token=x",
		"https://mcp.example.com/mcp?Key=x",
		"https://mcp.example.com/mcp?github-token=x",
		"http://mcp.example.com/mcp",
		"http://192.168.1.4/mcp",
		"ftp://mcp.example.com/mcp",
		"https:///mcp",
		"https://mcp.example.com:99999/mcp",
	}
	for _, raw := range refused {
		if got, err := CanonicalToolServerTarget(raw); !errors.Is(err, ErrToolServerURL) {
			t.Errorf("CanonicalToolServerTarget(%q) = %+v, %v; want ErrToolServerURL", raw, got, err)
		}
	}
}

func TestToolServerTargetMatchesOnlyTheExactTarget(t *testing.T) {
	target, err := CanonicalToolServerTarget("https://mcp.example.com/mcp?tenant=a")
	if err != nil {
		t.Fatal(err)
	}
	same := []string{"https://MCP.example.com:443/mcp?tenant=a", "https://mcp.example.com/mcp?tenant=a"}
	for _, raw := range same {
		if !target.Matches(mustParseURL(t, raw)) {
			t.Errorf("%s does not match %s", raw, target.URL)
		}
	}
	other := []string{
		"https://mcp.example.com/mcp",
		"https://mcp.example.com/mcp?tenant=b",
		"https://mcp.example.com/mcp/",
		"https://mcp.example.com/other?tenant=a",
		"https://mcp.example.com:8443/mcp?tenant=a",
		"https://other.example.com/mcp?tenant=a",
	}
	for _, raw := range other {
		if target.Matches(mustParseURL(t, raw)) {
			t.Errorf("%s matches %s", raw, target.URL)
		}
	}
	if target.Matches(nil) {
		t.Error("a nil URL matches")
	}
}

func TestAddressClassOfSortsLoopbackPrivateAndPublic(t *testing.T) {
	cases := map[string]AddressClass{
		"127.0.0.1": AddressLoopback, "::1": AddressLoopback, "::ffff:127.0.0.1": AddressLoopback,
		"10.1.2.3": AddressPrivate, "169.254.169.254": AddressPrivate, "fd00::1": AddressPrivate, "64:ff9b:1::a00:1": AddressPrivate,
		"93.184.216.34": AddressPublic, "2606:4700::1111": AddressPublic,
	}
	for text, want := range cases {
		if got := AddressClassOf(netip.MustParseAddr(text)); got != want {
			t.Errorf("AddressClassOf(%s) = %s, want %s", text, got, want)
		}
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
