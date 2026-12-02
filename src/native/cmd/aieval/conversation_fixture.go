package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ai/pi"
	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// fixtureToolNames are the tools the conversation eval lets run: they read only the fake sources and the capability
// table. Every other call is refused, so a reply can never open a link or an app, list apps or change anything.
var fixtureToolNames = map[string]bool{
	tools.ReadSelectionToolName:   true,
	"read_clipboard":              true,
	codemode.CapabilitiesToolName: true,
}

// fixtureOnlyPolicy refuses every call but a fixture tool's, then applies the conversation's own policy.
type fixtureOnlyPolicy struct {
	inner agent.Policy
}

func (p fixtureOnlyPolicy) Decide(call backend.ToolCall, tool agent.Tool) agent.Decision {
	if !fixtureToolNames[call.Function.Name] {
		return agent.Refuse("this is an evaluation: only the tools under test run")
	}
	return p.inner.Decide(call, tool)
}

// offlinePiHost writes a script into dir that runs the pi host at script with every fetch outside the backend refused,
// so pi's own web tools reach nothing. It returns the script's path.
func offlinePiHost(dir, script string, client *backend.Client) (string, error) {
	host, err := filepath.Abs(script)
	if err != nil {
		return "", err
	}
	baseURL, _, _, err := client.PiAccess()
	if err != nil {
		return "", err
	}
	origin, _ := json.Marshal(baseURL + "/")
	hostURL, _ := json.Marshal((&url.URL{Scheme: "file", Path: host}).String())
	source := fmt.Sprintf(`const backend = %s;
const fetchBackendOnly = globalThis.fetch;
globalThis.fetch = (input, init) => {
  const target = String(input?.url ?? input);
  if (!target.startsWith(backend)) return Promise.reject(new Error('aieval: the web is off in this evaluation'));
  return fetchBackendOnly(input, init);
};
await import(%s);
`, origin, hostURL)
	path := filepath.Join(dir, "offline-host.mjs")
	return path, os.WriteFile(path, []byte(source), 0o600)
}

// roleRecorder notes the model role of every chat request the backend client sends, and of every pi reply.
type roleRecorder struct {
	inner platform.HTTP
	mu    sync.Mutex
	roles []string
}

func (r *roleRecorder) Do(req *http.Request) (*http.Response, error) {
	if role := req.Header.Get(backend.RoleHeader); role != "" && req.Method == http.MethodPost {
		r.note(role)
	}
	return r.inner.Do(req)
}

func (r *roleRecorder) note(role string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.roles = append(r.roles, role)
}

// take returns the roles noted since the last take.
func (r *roleRecorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	roles := slices.Clone(r.roles)
	r.roles = nil
	return roles
}

// roleNotingEngine is a pi engine that notes its role for each reply it runs.
type roleNotingEngine struct {
	engine *pi.Engine
	role   string
	roles  *roleRecorder
}

func (e roleNotingEngine) Run(ctx context.Context, run agent.ExternalRun, history []backend.Message) error {
	e.roles.note(e.role)
	return e.engine.Run(ctx, run, history)
}

// markedSelection is a summon over an app whose selected text is selectionMarker.
type markedSelection struct{}

func (markedSelection) Current(context.Context) (selection.Summon, error) {
	return selection.Summon{Generation: 1, App: platform.WindowApp{PID: 1, Name: "TextEdit"}}, nil
}

func (markedSelection) Read(context.Context, selection.Summon) (string, error) {
	return "The selected note reads: " + selectionMarker + ".", nil
}
