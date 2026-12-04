package toolservers

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// statusLabels are the words and tones of each server status.
var statusLabels = map[api.ToolServerStatus]api.Accessory{
	api.ToolServerReady:           {Text: "Ready", Tone: api.ToneSuccess},
	api.ToolServerStarting:        {Text: "Starting", Tone: api.ToneMuted},
	api.ToolServerIdle:            {Text: "Idle", Tone: api.ToneMuted},
	api.ToolServerFailed:          {Text: "Failed", Tone: api.ToneDanger},
	api.ToolServerNeedsCredential: {Text: "Needs credential", Tone: api.ToneWarning},
	api.ToolServerNeedsBinding:    {Text: "Needs binding", Tone: api.ToneWarning},
	api.ToolServerNeedsApproval:   {Text: "Needs approval", Tone: api.ToneWarning},
	api.ToolServerChanged:         {Text: "Changed since approval", Tone: api.ToneWarning},
	api.ToolServerNeedsSignIn:     {Text: "Needs sign-in", Tone: api.ToneWarning},
	api.ToolServerSigningIn:       {Text: "Signing in", Tone: api.ToneMuted},
	api.ToolServerDisabled:        {Text: "Disabled", Tone: api.ToneMuted},
	api.ToolServerUnavailable:     {Text: "Unavailable", Tone: api.ToneDanger},
	api.ToolServerChecking:        {Text: "Checking", Tone: api.ToneMuted},
}

// serverListView is the list of servers, with add, paste and import in the action menu. It paints the host's cached
// rows at once and refreshes them in place after paint, so opening it never waits for programs to be resolved and
// hashed.
func serverListView(ctx api.Context) (api.View, error) {
	items, err := itemsOf(ctx, ctx.ToolServers().List)
	if err != nil {
		return api.View{}, err
	}
	sources, err := ctx.ToolServers().ImportSources()
	if err != nil {
		return api.View{}, err
	}
	view := api.ListView(listTitle, items...)
	view.Placeholder = "Search MCP Servers"
	view.Refresh = &api.Refresh{Ref: &api.ActionRef{ID: refRefresh}, Immediate: true}
	view.Actions = setupActions(sources)
	return view, nil
}

// freshItems are the rows of a fresh overview.
func freshItems(ctx api.Context) ([]api.Item, error) {
	return itemsOf(ctx, ctx.ToolServers().Refresh)
}

// itemsOf are one row per server list lists, or the setup rows when there is none.
func itemsOf(ctx api.Context, list func() ([]api.ToolServer, error)) ([]api.Item, error) {
	servers, err := list()
	if err != nil {
		return nil, err
	}
	if len(servers) == 0 {
		sources, err := ctx.ToolServers().ImportSources()
		if err != nil {
			return nil, err
		}
		return setupRows(sources), nil
	}
	items := make([]api.Item, 0, len(servers))
	for _, server := range servers {
		items = append(items, serverRow(server))
	}
	return items, nil
}

// setupRows are the ways to add a first server: add one, paste a config, or import another app's list.
func setupRows(sources []api.ToolServerImportSource) []api.Item {
	actions := setupActions(sources)
	items := make([]api.Item, 0, len(actions))
	for _, action := range actions {
		primary := action
		items = append(items, api.Item{ID: "setup:" + action.Title, Title: action.Title, Subtitle: action.Subtitle, Icon: action.Icon, Primary: &primary})
	}
	return items
}

// serverRow shows a server: its id, what it runs, its status and tool count. Enter does what it needs next.
func serverRow(server api.ToolServer) api.Item {
	accessories := []api.Accessory{statusLabels[server.Status]}
	if server.ToolsKnown {
		accessories = append(accessories, api.Accessory{Text: countLabel(server.ToolCount, "tool"), Tone: api.ToneMuted})
	}
	icon := "terminal"
	if server.Transport == "http" {
		icon = "globe"
	}
	actions := serverActions(server)
	primary := actions[0]
	return api.Item{
		ID: server.ID, Title: server.ID, Subtitle: server.Summary, Icon: icon, Accessories: accessories,
		Keywords: []string{server.Summary, string(server.Status)}, Primary: &primary, Actions: actions[1:],
		Detail: &api.Detail{Title: server.ID, Text: serverDetail(server)},
	}
}

// serverDetail is the plan and state of a server in plain text: host data only.
func serverDetail(server api.ToolServer) string {
	var lines []string
	if server.Program != "" {
		lines = append(lines, "Runs: "+strings.TrimSpace(server.Program+" "+strings.Join(server.Args, " ")))
	}
	if server.StandingGrant {
		lines = append(lines, standingGrantWarning)
	}
	if server.Reason != "" {
		lines = append(lines, "Reason: "+server.Reason)
	}
	for _, slot := range server.Credentials {
		lines = append(lines, "Credential "+referenceText(slot.Kind, slot.Name)+" for "+slot.Sink+": "+slot.State)
	}
	if text, ok := signInLines[server.SignIn]; ok {
		lines = append(lines, text)
	}
	return strings.Join(lines, "\n")
}

// signInLines say where a remote server's OAuth sign-in stands. The tokens stay in the keychain.
var signInLines = map[string]string{
	signInNeeded:    "Sign-in: needed. Sign In opens the server's sign-in page in your browser.",
	signInSigningIn: "Sign-in: waiting for your browser.",
	signInSignedIn:  "Sign-in: signed in. The tokens stay in the keychain and go only to this endpoint.",
}

// standingGrantWarning says what approving an unpinned package-manager command means.
const standingGrantWarning = "Unpinned package: approving it runs whatever version the registry serves later."

func referenceText(kind, name string) string {
	return "${" + kind + ":" + name + "}"
}
