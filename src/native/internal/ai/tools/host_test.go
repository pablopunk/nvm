package tools

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// recordingHost answers every host operation with apps, or with failure when set, and keeps the calls it was sent.
type recordingHost struct {
	apps    []api.App
	failure *api.Failure
	calls   []protocol.ServiceCall
}

func (h *recordingHost) Serve(_ context.Context, call protocol.ServiceCall) protocol.ServiceReply {
	h.calls = append(h.calls, call)
	if h.failure != nil {
		return protocol.ServiceReply{Failure: h.failure}
	}
	if call.Op == protocol.OpLaunch {
		return protocol.ServiceReply{}
	}
	data, _ := json.Marshal(h.apps)
	return protocol.ServiceReply{Data: data}
}

func appToolsOver(t *testing.T, host HostOperations) Set {
	t.Helper()
	set, err := Standard(Deps{Home: home, FS: fake.NewFS(), Shell: fake.NewShell(), Clipboard: fake.NewClipboard(), Host: host,
		Canonicalize: func(path string) (string, error) { return path, nil }})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func runTool(t *testing.T, set Set, name, arguments string) (string, error) {
	t.Helper()
	tool, ok := set.Tools.Lookup(name)
	if !ok {
		t.Fatalf("no tool %q", name)
	}
	result, err := tool.Run(context.Background(), json.RawMessage(arguments))
	return result.Text, err
}

// The app tools send the desktop.apps operations an extension's Apps().Search and Launch send, with the same
// plain JSON arguments, so one definition and one implementation answers both.
func TestAppToolsCallTheExtensionAppOperations(t *testing.T) {
	host := &recordingHost{apps: []api.App{{ID: "safari", Name: "Safari", Path: appPath("Safari")}}}
	set := appToolsOver(t, host)
	for _, arguments := range []string{`{}`, `{"query":"saf"}`} {
		if _, err := runTool(t, set, "list_apps", arguments); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := runTool(t, set, "open_app", `{"name":"safari"}`); err != nil {
		t.Fatal(err)
	}
	launch, _ := json.Marshal(protocol.PathArgs{Path: appPath("Safari")})
	want := []protocol.ServiceCall{
		{Service: protocol.ServiceDesktopApps, Op: protocol.OpSearch, Args: json.RawMessage(`{"query":""}`)},
		{Service: protocol.ServiceDesktopApps, Op: protocol.OpSearch, Args: json.RawMessage(`{"query":"saf"}`)},
		{Service: protocol.ServiceDesktopApps, Op: protocol.OpSearch, Args: json.RawMessage(`{"query":"safari"}`)},
		{Service: protocol.ServiceDesktopApps, Op: protocol.OpLaunch, Args: launch},
	}
	if len(host.calls) != len(want) {
		t.Fatalf("calls = %+v; want %+v", host.calls, want)
	}
	for i, call := range host.calls {
		if call.Service != want[i].Service || call.Op != want[i].Op || string(call.Args) != string(want[i].Args) {
			t.Fatalf("call %d = %s %s %s; want %s %s %s", i, call.Service, call.Op, call.Args, want[i].Service, want[i].Op, want[i].Args)
		}
		if !json.Valid(mustMarshal(t, call)) {
			t.Fatalf("call %d does not encode as the wire shape", i)
		}
	}
}

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A refusal or failure of the host reaches the model in the host's words, and nothing is listed or opened.
func TestAHostRefusalFailsTheAppTool(t *testing.T) {
	host := &recordingHost{failure: &api.Failure{Code: api.CodePermission, Message: "the host refused it"}}
	set := appToolsOver(t, host)
	for _, call := range [][2]string{{"list_apps", `{}`}, {"open_app", `{"name":"safari"}`}} {
		if _, err := runTool(t, set, call[0], call[1]); err == nil || !strings.Contains(err.Error(), "the host refused it") {
			t.Fatalf("%s: err = %v", call[0], err)
		}
	}
}

// rightToLeftOverride is a character that reorders the text after it without drawing anything.
const rightToLeftOverride = rune(0x202E)

// An app's name is the app's own words: a character that draws nothing or reorders the text reaches the model written
// out, so a name cannot hide text in the listing.
func TestListedAppNamesShowHiddenCharacters(t *testing.T) {
	host := &recordingHost{apps: []api.App{{Name: "Safari" + string(rightToLeftOverride) + "exe", Path: appPath("Safari")}}}
	text, err := runTool(t, appToolsOver(t, host), "list_apps", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(text, rightToLeftOverride) || !strings.Contains(text, `\u{202E}`) {
		t.Fatalf("listing = %q; want the override written out", text)
	}
}

// Without host operations the conversation offers no app tools rather than tools that reach the OS another way.
func TestNoHostMeansNoAppTools(t *testing.T) {
	set := appToolsOver(t, nil)
	for _, name := range []string{"list_apps", "open_app"} {
		if _, ok := set.Tools.Lookup(name); ok {
			t.Fatalf("%s is offered without host operations", name)
		}
	}
}

// The tools' manifest declares desktop.apps and nothing else, so the host services refuse every other area, such as
// the shell or quitting every app, whatever a tool sends.
func TestTheToolsManifestReachesOnlyTheAppOperations(t *testing.T) {
	manifest := HostManifest()
	if !slices.Equal(manifest.Capabilities, []api.Capability{api.CapabilityDesktopApps}) || manifest.ID != HostIdentity.ID {
		t.Fatalf("manifest = %+v", manifest)
	}
	shell := fake.NewShell()
	shell.SetApps([]platform.App{{Name: "Safari", ID: "safari", Path: appPath("Safari")}}, nil)
	host := services.New(services.Deps{Clock: fake.NewClock(), Shell: shell}, manifest)
	defer func() { _ = host.Close() }()
	for _, call := range []protocol.ServiceCall{
		{Service: protocol.ServiceDesktopShell, Op: protocol.OpExec, Args: json.RawMessage(`{"command":"ls"}`)},
		{Service: protocol.ServiceDesktopApps, Op: protocol.OpQuitAll},
		{Service: protocol.ServiceDesktopClipboard, Op: protocol.OpReadText},
	} {
		reply := host.Serve(context.Background(), call)
		if reply.Failure == nil || reply.Failure.Code != api.CodePermission {
			t.Fatalf("%s %s = %+v; want a permission refusal", call.Service, call.Op, reply)
		}
	}
	var apps []api.App
	if err := callHost(context.Background(), host, protocol.ServiceDesktopApps, protocol.OpList, nil, &apps); err != nil || len(apps) != 1 {
		t.Fatalf("list = %+v, %v", apps, err)
	}
}
