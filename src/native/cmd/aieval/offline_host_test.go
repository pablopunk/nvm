package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeHost stands in for the pi host: it reports whether the web is off, then posts model requests with and without a
// role, reads the active model, and tries the web and a redirect, printing each outcome.
const fakeHost = `const backend = process.argv[2];
console.log('web ' + process.env.NEVERMIND_PI_WEB);
const outcome = (promise) => promise.then((r) => 'ok ' + r.status, () => 'refused');
console.log('role ' + await outcome(fetch(backend + '/api/v1/chat/completions', { method: 'POST', headers: { 'X-Nevermind-AI-Model': 'fast' } })));
console.log('continuation ' + await outcome(fetch(new Request(backend + '/api/v1/chat/completions', { method: 'POST', headers: { 'x-nevermind-ai-model': 'smart' } }))));
console.log('missing ' + await outcome(fetch(backend + '/api/v1/chat/completions', { method: 'POST' })));
console.log('lookup ' + await outcome(fetch(backend + '/api/v1/active-model?model=fast')));
console.log('web ' + await outcome(fetch('https://example.com/')));
console.log('redirect ' + await outcome(fetch(backend + '/away')));
`

// The eval's pi host turns the web extension off, reaches only the backend, follows no redirect, and notes the role of
// every model request it posts, "missing" when one has none.
func TestTheOfflinePiHostReachesOnlyTheBackendAndNotesRoles(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, "https://example.com/", http.StatusFound)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	host := filepath.Join(dir, "host.mjs")
	if err := os.WriteFile(host, []byte(`await import('./fake.mjs');`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fake.mjs"), []byte(fakeHost), 0o600); err != nil {
		t.Fatal(err)
	}
	roles := filepath.Join(dir, "roles")
	wrapper, err := offlinePiHost(dir, host, roles, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, wrapper, server.URL).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v: %s", err, out)
	}
	for _, want := range []string{"web off", "role ok 200", "continuation ok 200", "missing ok 200", "lookup ok 200", "web refused", "redirect refused"} {
		if !strings.Contains(string(out), want+"\n") {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if got := piRolesIn(roles); !slices.Equal(got, []string{"fast", "smart", "missing"}) {
		t.Fatalf("roles = %v, want [fast smart missing]", got)
	}
}
