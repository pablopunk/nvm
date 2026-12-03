package toolservers

import (
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// fakeServers is a server list in memory that records the changes the built-in asks for.
type fakeServers struct {
	api.ToolServers
	servers  []api.ToolServer
	sources  []api.ToolServerImportSource
	calls    []string
	previews map[string]api.ToolServerImportPreview
}

func (f *fakeServers) List() ([]api.ToolServer, error)                      { return f.servers, nil }
func (f *fakeServers) ImportSources() ([]api.ToolServerImportSource, error) { return f.sources, nil }
func (f *fakeServers) Approve(id string) error                              { f.calls = append(f.calls, "approve "+id); return nil }
func (f *fakeServers) SetEnabled(id string, on bool) error {
	f.calls = append(f.calls, "enabled "+id)
	return nil
}
func (f *fakeServers) Tools(string) ([]api.ToolServerTool, error) {
	return []api.ToolServerTool{{Name: "echo"}}, nil
}
func (f *fakeServers) SaveImport(token string) ([]string, error)    { return []string{"fixture"}, nil }
func (f *fakeServers) Grants(string) ([]api.ToolServerGrant, error) { return nil, nil }
func (f *fakeServers) PreviewImport(source, text string) (api.ToolServerImportPreview, error) {
	f.calls = append(f.calls, "preview "+source+" "+text)
	return api.ToolServerImportPreview{Token: "t1", Servers: []api.ToolServerImportEntry{{ID: "fixture", Program: "/bin/fixture"}}}, nil
}

type fakeNavigation struct{ api.Navigation }

func (fakeNavigation) Push(view *api.View) api.Result { return api.Result{View: view} }
func (fakeNavigation) Replace(view *api.View) api.Result {
	return api.Result{View: view, Navigation: api.NavReplace}
}

type fakeContext struct {
	api.Context
	servers *fakeServers
}

func (c fakeContext) ToolServers() api.ToolServers { return c.servers }
func (c fakeContext) Navigation() api.Navigation   { return fakeNavigation{} }

func open(t *testing.T, servers *fakeServers) api.View {
	t.Helper()
	result, err := Extension{}.RunAction(fakeContext{servers: servers}, api.Invocation{Ref: api.ActionRef{ID: CommandID}})
	if err != nil || result.View == nil {
		t.Fatalf("open = %+v, %v", result, err)
	}
	if err := result.View.Validate(); err != nil {
		t.Fatalf("the list does not validate: %v", err)
	}
	return *result.View
}

func TestEmptyListOffersAddPasteAndOneImportRowPerSource(t *testing.T) {
	view := open(t, &fakeServers{sources: []api.ToolServerImportSource{{Source: "cursor", Title: "Cursor"}}})
	var titles []string
	for _, item := range view.Items {
		titles = append(titles, item.Title)
	}
	if strings.Join(titles, "|") != "Add MCP Server|Paste Config|Import from Cursor" {
		t.Fatalf("rows = %v", titles)
	}
	if prompt := view.Items[0].Primary; prompt == nil || prompt.Kind != api.ActionPushView || prompt.View.Form == nil {
		t.Fatalf("Add MCP Server = %+v; want the palette prompt", prompt)
	}
}

func TestEnterDoesWhatEachServerNeedsNext(t *testing.T) {
	view := open(t, &fakeServers{servers: []api.ToolServer{
		{ID: "ready", Status: api.ToolServerReady, ToolsKnown: true, ToolCount: 2},
		{ID: "new", Status: api.ToolServerNeedsApproval, Program: "/usr/bin/new", Args: []string{"--stdio"}, StandingGrant: true},
		{ID: "secret", Status: api.ToolServerNeedsCredential, Credentials: []api.ToolServerSlot{{Kind: "secret", Name: "token", Sink: "env TOKEN", State: "missing"}}},
		{ID: "off", Status: api.ToolServerDisabled},
	}})
	ready, approve, secret, off := view.Items[0], view.Items[1], view.Items[2], view.Items[3]
	if ready.Primary.Ref.ID != refTools || ready.Accessories[1].Text != "2 tools" {
		t.Fatalf("ready row = %+v; want Show Tools and the tool count", ready)
	}
	if approve.Primary.Ref.ID != refApprove || approve.Primary.Confirm == nil ||
		!strings.Contains(approve.Primary.Confirm.Message, "/usr/bin/new --stdio") || !strings.Contains(approve.Primary.Confirm.Message, "Unpinned") {
		t.Fatalf("approve = %+v; want a confirmation that names the exact program and the standing grant", approve.Primary)
	}
	if secret.Primary.Kind != api.ActionToolServerCredential || secret.Primary.Credential.Name != "token" {
		t.Fatalf("secret = %+v; want the host-owned secret-entry action", secret.Primary)
	}
	if off.Primary.Ref.ID != refEnable {
		t.Fatalf("off = %+v; want Enable", off.Primary)
	}
	for _, item := range view.Items {
		titles := map[string]bool{}
		for _, action := range append([]api.Action{*item.Primary}, item.Actions...) {
			if titles[action.Title] {
				t.Fatalf("row %s lists %q twice", item.ID, action.Title)
			}
			titles[action.Title] = true
		}
	}
}

func TestTypedServerIsPreviewedInPlaceOfThePromptAndSavedFromTheSaveRow(t *testing.T) {
	servers := &fakeServers{}
	ctx := fakeContext{servers: servers}
	in := api.Invocation{
		Ref:  api.ActionRef{ID: refPreview, Args: map[string]string{argSource: api.ToolServerSourceTyped}},
		Form: api.FormValues{promptField: api.TextValue("/bin/fixture")},
	}
	result, err := Extension{}.RunAction(ctx, in)
	if err != nil || result.View == nil || result.Navigation != api.NavReplace {
		t.Fatalf("preview = %+v, %v; want the preview replacing the prompt", result, err)
	}
	save := result.View.Items[len(result.View.Items)-1]
	if save.Primary == nil || save.Primary.Ref.ID != refSaveImport || save.Primary.Ref.Args[argToken] != "t1" {
		t.Fatalf("save row = %+v", save)
	}
	saved, err := Extension{}.RunAction(ctx, api.Invocation{Ref: *save.Primary.Ref})
	if err != nil || saved.Navigation != api.NavPop {
		t.Fatalf("save = %+v, %v; want back to the list", saved, err)
	}
}
