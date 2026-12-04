package toolservers

import (
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// fakeServers is a server list in memory that records the calls the built-in makes. Refresh and Tools fail unless a
// test sets them, so a test sees when the built-in reaches for them.
type fakeServers struct {
	api.ToolServers
	servers []api.ToolServer
	fresh   []api.ToolServer
	sources []api.ToolServerImportSource
	calls   []string
}

func (f *fakeServers) record(call string) { f.calls = append(f.calls, call) }

func (f *fakeServers) List() ([]api.ToolServer, error) { f.record("list"); return f.servers, nil }
func (f *fakeServers) Refresh() ([]api.ToolServer, error) {
	f.record("refresh")
	return f.fresh, nil
}
func (f *fakeServers) ImportSources() ([]api.ToolServerImportSource, error) { return f.sources, nil }
func (f *fakeServers) Approve(id, plan string) error {
	f.record("approve " + id + " " + plan)
	return nil
}
func (f *fakeServers) UseExistingCredential(id, plan, kind, name string) error {
	f.record("use " + id + " " + plan + " " + name)
	return nil
}
func (f *fakeServers) Test(id string) (int, error) { f.record("test " + id); return 3, nil }
func (f *fakeServers) Tools(string) ([]api.ToolServerTool, error) {
	f.record("tools")
	return nil, errors.New("the server failed repeatedly; test or edit it to try again")
}
func (f *fakeServers) SaveImport(token string) ([]string, error) { return []string{"fixture"}, nil }
func (f *fakeServers) HeldImport(token string) (api.ToolServerImportPreview, error) {
	f.record("held " + token)
	return api.ToolServerImportPreview{Token: token, Servers: []api.ToolServerImportEntry{{ID: "fixture", Program: "/bin/fixture"}}}, nil
}

type fakeNavigation struct{ api.Navigation }

func (fakeNavigation) Push(view *api.View) api.Result { return api.Result{View: view} }

type fakeContext struct {
	api.Context
	servers *fakeServers
}

func (c fakeContext) ToolServers() api.ToolServers { return c.servers }
func (c fakeContext) Navigation() api.Navigation   { return fakeNavigation{} }

func run(t *testing.T, servers *fakeServers, ref api.ActionRef) api.Result {
	t.Helper()
	result, err := Extension{}.RunAction(fakeContext{servers: servers}, api.Invocation{Ref: ref})
	if err != nil {
		t.Fatalf("%s: %v", ref.ID, err)
	}
	return result
}

func open(t *testing.T, servers *fakeServers) api.View {
	t.Helper()
	result := run(t, servers, api.ActionRef{ID: CommandID})
	if result.View == nil {
		t.Fatalf("open = %+v", result)
	}
	if err := result.View.Validate(); err != nil {
		t.Fatalf("the list does not validate: %v", err)
	}
	return *result.View
}

func TestEmptyListOffersHostOwnedAddAndPasteAndOneImportRowPerSource(t *testing.T) {
	view := open(t, &fakeServers{sources: []api.ToolServerImportSource{{Source: "cursor", Title: "Cursor"}}})
	var titles []string
	for _, item := range view.Items {
		titles = append(titles, item.Title)
	}
	if strings.Join(titles, "|") != "Add MCP Server|Paste Config|Import from Cursor" {
		t.Fatalf("rows = %v", titles)
	}
	for _, item := range view.Items[:2] {
		if item.Primary.Kind != api.ActionToolServerConfig || item.Primary.Ref == nil || item.Primary.Ref.ID != refPreviewHeld {
			t.Fatalf("%s = %+v; want the host-owned config editor that hands back a held preview", item.Title, item.Primary)
		}
	}
}

// TestFirstPaintUsesTheCachedListAndRefreshesAfterPaint: opening the list reads only the cached rows; the fresh
// overview, which resolves and hashes programs, runs as the view's immediate refresh after paint.
func TestFirstPaintUsesTheCachedListAndRefreshesAfterPaint(t *testing.T) {
	servers := &fakeServers{servers: []api.ToolServer{{ID: "a", Status: api.ToolServerChecking}}}
	view := open(t, servers)
	if strings.Join(servers.calls, ",") != "list" {
		t.Fatalf("calls before paint = %v; want only the cached list", servers.calls)
	}
	if view.Refresh == nil || !view.Refresh.Immediate || view.Refresh.Ref.ID != refRefresh {
		t.Fatalf("refresh = %+v; want an immediate refresh after paint", view.Refresh)
	}
	run(t, servers, *view.Refresh.Ref)
	if servers.calls[len(servers.calls)-1] != "refresh" {
		t.Fatalf("calls = %v; want the refresh to compute a fresh list", servers.calls)
	}
}

func TestEnterDoesWhatEachServerNeedsNextWithThePlanItShowed(t *testing.T) {
	view := open(t, &fakeServers{servers: []api.ToolServer{
		{ID: "ready", Status: api.ToolServerReady, ToolsKnown: true, ToolCount: 2, Plan: "p0"},
		{ID: "new", Status: api.ToolServerNeedsApproval, Program: "/usr/bin/new", Args: []string{"--stdio"}, StandingGrant: true, Plan: "p1"},
		{ID: "secret", Status: api.ToolServerNeedsCredential, Plan: "p2", Credentials: []api.ToolServerSlot{{Kind: "secret", Name: "token", Sink: "env TOKEN", State: "missing"}}},
		{ID: "moved", Status: api.ToolServerNeedsBinding, Program: "/usr/bin/moved", Plan: "p3", Credentials: []api.ToolServerSlot{{Kind: "secret", Name: "token", Sink: "env TOKEN", State: "needs-binding"}}},
		{ID: "off", Status: api.ToolServerDisabled},
	}})
	ready, approve, secret, moved, off := view.Items[0], view.Items[1], view.Items[2], view.Items[3], view.Items[4]
	if ready.Primary.Ref.ID != refTools || ready.Accessories[1].Text != "2 tools" {
		t.Fatalf("ready row = %+v; want Show Tools and the tool count", ready)
	}
	if approve.Primary.Ref.ID != refApprove || approve.Primary.Ref.Args[argPlan] != "p1" || approve.Primary.Confirm == nil ||
		!strings.Contains(approve.Primary.Confirm.Message, "/usr/bin/new --stdio") || !strings.Contains(approve.Primary.Confirm.Message, "Unpinned") {
		t.Fatalf("approve = %+v; want a confirmation that names the exact program and carries its plan", approve.Primary)
	}
	if secret.Primary.Kind != api.ActionToolServerCredential || secret.Primary.Credential.Plan != "p2" {
		t.Fatalf("secret = %+v; want the host-owned prompt bound to the plan shown", secret.Primary)
	}
	if moved.Primary.Ref.ID != refUseExisting || moved.Primary.Ref.Args[argPlan] != "p3" || moved.Primary.Confirm == nil ||
		!strings.Contains(moved.Primary.Confirm.Message, "/usr/bin/moved") {
		t.Fatalf("use existing = %+v; want a confirmation that names the destination and carries the plan", moved.Primary)
	}
	if off.Primary.Ref.ID != refEnable {
		t.Fatalf("off = %+v; want Enable", off.Primary)
	}
	servers := &fakeServers{}
	run(t, servers, *approve.Primary.Ref)
	if servers.calls[0] != "approve new p1" {
		t.Fatalf("calls = %v; want the approval of the plan shown", servers.calls)
	}
}

// TestTestActionRunsTheHostTestThatClearsFailures: the palette's Test reaches Host.Test, the one path that clears a
// server stopped after repeated failures, not a plain start.
func TestTestActionRunsTheHostTestThatClearsFailures(t *testing.T) {
	servers := &fakeServers{}
	result := run(t, servers, api.ActionRef{ID: refTest, Args: map[string]string{argServer: "broken"}})
	if servers.calls[0] != "test broken" || result.Toast == nil || result.Toast.Tone != "success" {
		t.Fatalf("calls = %v, toast = %+v; want the host's Test and its outcome", servers.calls, result.Toast)
	}
	for _, call := range servers.calls {
		if call == "tools" {
			t.Fatal("Test started the server without clearing its failures")
		}
	}
}

func TestHeldPreviewIsShownAndSavedFromTheSaveRow(t *testing.T) {
	servers := &fakeServers{}
	result := run(t, servers, api.ActionRef{ID: refPreviewHeld, Args: map[string]string{argToken: "t1"}})
	if result.View == nil || servers.calls[0] != "held t1" {
		t.Fatalf("preview = %+v, calls = %v", result, servers.calls)
	}
	save := result.View.Items[len(result.View.Items)-1]
	if save.Primary == nil || save.Primary.Ref.ID != refSaveImport || save.Primary.Ref.Args[argToken] != "t1" {
		t.Fatalf("save row = %+v", save)
	}
	if saved := run(t, servers, *save.Primary.Ref); saved.Navigation != api.NavPop {
		t.Fatalf("save = %+v; want back to the list", saved)
	}
}
