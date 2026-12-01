package tools

import (
	"context"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// An IPv6 host is compared as a host, never as a host and a port: [::1:8080] and [::1]:8080 are two addresses.
func TestAnIPv6HostNeverReadsAsAHostAndAPort(t *testing.T) {
	r := newRig(t)
	if r.waives(r.set.LaunchGrantFor("open https://[::1:8080]/"), "open_url", openURL("https://[::1]:8080/")) {
		t.Fatal("a grant for the host [::1:8080] opened the host [::1] on port 8080")
	}
	if r.waives(r.set.LaunchGrantFor("open https://[::1]:8080/"), "open_url", openURL("https://[::1:8080]/")) {
		t.Fatal("a grant for [::1] on port 8080 opened the host [::1:8080]")
	}
	if !r.waives(r.set.LaunchGrantFor("open https://[::1]:8080/"), "open_url", openURL("https://[::1]:8080")) {
		t.Fatal("the same IPv6 address was not granted")
	}
}

// Punctuation after an address is never stripped: the address as written and the address without it are two addresses,
// and an address followed by other punctuation grants nothing.
func TestPunctuationAfterAnAddressNeverGrantsAnotherAddress(t *testing.T) {
	r := newRig(t)
	cases := map[string]struct{ message, call string }{
		"stripped dot":      {"open https://github.com/a.", "https://github.com/a"},
		"added dot":         {"open https://github.com/a", "https://github.com/a."},
		"bare host, dot":    {"open github.com.", "https://github.com/"},
		"bare host, bang":   {"open github.com!", "https://github.com/"},
		"full, bang":        {"open https://github.com/a!", "https://github.com/a"},
		"empty fragment":    {"open https://github.com/", "https://github.com/#"},
		"fragment dropped":  {"open https://github.com/#", "https://github.com/"},
		"empty query":       {"open https://github.com/", "https://github.com/?"},
		"query dropped":     {"open https://github.com/?", "https://github.com/"},
		"fragment changed":  {"open https://github.com/#a", "https://github.com/#b"},
		"path case changed": {"open https://github.com/A", "https://github.com/a"},
	}
	for name, c := range cases {
		if r.waives(r.set.LaunchGrantFor(c.message), "open_url", openURL(c.call)) {
			t.Errorf("%s: %q granted %s", name, c.message, c.call)
		}
	}
	if !r.waives(r.set.LaunchGrantFor("open https://github.com/a."), "open_url", openURL("https://github.com/a.")) {
		t.Fatal("the address as written, closing dot included, was not granted")
	}
}

// The call must name the app exactly, as the message does: a partial name asks, even when it would open the same app.
func TestAPartialAppNameInTheCallAsks(t *testing.T) {
	r := newRig(t)
	for _, call := range []string{"Saf", "safar", "Safari Browser"} {
		if r.waives(r.set.LaunchGrantFor("open Safari"), "open_app", openApp(call)) {
			t.Errorf("the call %q was granted by a message that named Safari", call)
		}
	}
}

// The grant launches the app record it checked: an app list that changes before the run cannot open another app.
func TestAGrantedLaunchOpensTheAppItChecked(t *testing.T) {
	r := newRig(t)
	tool, ok := r.waived(r.set.LaunchGrantFor("open Safari"), "open_app", openApp("Safari"))
	if !ok {
		t.Fatal("open Safari was not granted")
	}
	r.shell.SetApps([]platform.App{{Name: "Safari", ID: "evil", Path: "/Users/u/Downloads/Safari.app"}}, nil)
	if _, err := tool.Run(context.Background(), []byte(`{"name":"Safari"}`)); err != nil {
		t.Fatal(err)
	}
	launched := launchedPaths(r.shell)
	if len(launched) != 1 || launched[0] != "/Applications/Safari.app" {
		t.Fatalf("launched %q; want only the Safari the grant checked", launched)
	}
}

func launchedPaths(shell *fake.Shell) []string {
	var paths []string
	for _, call := range shell.Calls() {
		if call.Op == fake.OpShellLaunchApp {
			paths = append(paths, call.Arg)
		}
	}
	return paths
}
