//go:build rig

package rigtest

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// liveBackend is the production API a live journey reaches through a loopback proxy, since the rig build accepts only
// a loopback origin.
const liveBackend = "https://api.nvm.fyi"

// liveProxyAddress is where the loopback proxy listens.
const liveProxyAddress = "127.0.0.1:47123"

// TestLiveBuilderMakesRootWidgets runs only with NVM_RIG_LIVE=1: a user signs in to the real account (a person approves
// the logged code), asks the real builder for three root widgets in plain words, and the root shows what it made.
// It sends billed requests, so CI never runs it.
func TestLiveBuilderMakesRootWidgets(t *testing.T) {
	if os.Getenv("NVM_RIG_LIVE") != "1" {
		t.Skip("set NVM_RIG_LIVE=1 to sign in to production and run the real builder")
	}
	origin := startLiveProxy(t)
	// The HOME and the keychain file outlive the run, so a person approves a sign-in once and later runs reuse it.
	home := filepath.Join(filepath.Dir(filepath.Dir(ArtifactsDir(t))), "live-home")
	// NVM_RIG_LIVE_REUSE=1 shows the extensions the last run built instead of asking the builder again.
	reuse := os.Getenv("NVM_RIG_LIVE_REUSE") == "1"
	if !reuse {
		must(t, os.RemoveAll(filepath.Join(home, extensionsFolder)))
	}
	must(t, os.MkdirAll(home, 0o700))
	t.Setenv("NVM_RIG_KEYCHAIN_FILE", filepath.Join(home, "rig-keychain.json"))
	t.Cleanup(func() {
		_ = os.CopyFS(filepath.Join(ArtifactsDir(t), "extensions"), os.DirFS(filepath.Join(home, extensionsFolder)))
	})
	app := Launch(t, Options{Home: home, Backend: origin, Theme: "dark"})
	time.Sleep(30 * time.Second)

	openAccountPage(t, app)
	if _, err := app.WaitFor(signedInTemplate, 5*time.Second); err != nil {
		_, err = app.WaitFor(startSignInRow, elementWait)
		must(t, err)
		must(t, app.Key("Return"))
		waitForLiveSignIn(t, app)
	}
	shoot(t, app, "live-1-signed-in")
	hidePalette(t, app)

	prompts := []string{
		"Make a widget that shows the current weather in Barcelona under the search bar, with the temperature, conditions and today's high and low",
		"Make a widget that shows what's playing in Music or Spotify under the search bar",
		"Make a widget that shows my calendar events for today under the search bar",
	}
	if reuse {
		prompts = nil
	}
	for i, prompt := range prompts {
		before := extensionCount(home)
		must(t, app.SummonPalette())
		must(t, app.Type(prompt))
		waitSearchValue(t, app, prompt)
		time.Sleep(time.Second)
		must(t, app.Key("Return"))
		deadline := time.Now().Add(6 * time.Minute)
		for extensionCount(home) == before && time.Now().Before(deadline) {
			time.Sleep(2 * time.Second)
		}
		time.Sleep(45 * time.Second)
		shoot(t, app, "live-"+string(rune('2'+i))+"-builder-chat")
		hidePalette(t, app)
	}

	must(t, app.SummonPalette())
	time.Sleep(20 * time.Second)
	shoot(t, app, "live-5-root-widgets")
}

// waitForLiveSignIn logs each verification URL for a person to approve, asks for a new code when one expires, and
// returns once the account is signed in.
func waitForLiveSignIn(t *testing.T, app *App) {
	t.Helper()
	logged := ""
	deadline := time.Now().Add(40 * time.Minute)
	for time.Now().Before(deadline) {
		tree, err := app.Tree()
		must(t, err)
		var renew *Node
		expired := false
		for _, node := range tree.Nodes {
			switch {
			case node.Label == "Sign-in code expired":
				expired = true
			case node.Label == "Start a new sign-in" && renew == nil:
				renew = &node
			case strings.HasPrefix(node.Label, signedInTemplate):
				return
			case strings.HasPrefix(node.Label, "https://www.nvm.fyi/auth/device") && node.Label != logged:
				logged = node.Label
				t.Logf("SIGN-IN URL: %s", logged)
			}
		}
		if expired && renew != nil {
			must(t, app.ClickNode(*renew))
		}
		time.Sleep(5 * time.Second)
	}
	t.Fatal("nobody approved a sign-in within 40 minutes")
}

func extensionCount(home string) int {
	entries, _ := os.ReadDir(filepath.Join(home, extensionsFolder))
	return len(entries)
}

// startLiveProxy serves the production API on a loopback port and returns its origin.
func startLiveProxy(t *testing.T) string {
	t.Helper()
	target, err := url.Parse(liveBackend)
	must(t, err)
	proxy := httputil.NewSingleHostReverseProxy(target)
	direct := proxy.Director
	proxy.Director = func(r *http.Request) {
		direct(r)
		r.Host = target.Host
	}
	proxy.FlushInterval = -1
	// The port is fixed because the app keys its stored token by origin, so a token saved once works on every run.
	listener, err := net.Listen("tcp", liveProxyAddress)
	must(t, err)
	server := &http.Server{Handler: proxy}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return "http://" + listener.Addr().String()
}
