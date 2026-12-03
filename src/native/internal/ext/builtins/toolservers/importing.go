package toolservers

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// runImport previews another app's list or shows a preview the host holds (one the host-owned add or paste editor
// made), or saves a preview. The extension never sees the typed or pasted text.
func runImport(ctx api.Context, in api.Invocation) (api.Result, error) {
	servers := ctx.ToolServers()
	switch in.Ref.ID {
	case refSaveImport:
		saved, err := servers.SaveImport(in.Ref.Args[argToken])
		if err != nil {
			return api.Result{Toast: &api.Toast{Message: err.Error(), Tone: "error"}}, nil
		}
		return api.Result{Navigation: api.NavPop, Toast: &api.Toast{Message: "Saved " + strings.Join(saved, ", "), Tone: "success"}}, nil
	case refPreviewHeld:
		preview, err := servers.HeldImport(in.Ref.Args[argToken])
		if err != nil {
			return api.Result{Toast: &api.Toast{Message: err.Error(), Tone: "error"}}, nil
		}
		view := previewView(preview)
		return api.Result{View: &view}, nil
	}
	preview, err := servers.PreviewImport(in.Ref.Args[argSource])
	if err != nil {
		return api.Result{Toast: &api.Toast{Message: err.Error(), Tone: "error"}}, nil
	}
	view := previewView(preview)
	return ctx.Navigation().Push(&view), nil
}

// previewView shows, per server, exactly what will run and what still needs a value, then one Save row. Nothing is
// written or approved before Save.
func previewView(preview api.ToolServerImportPreview) api.View {
	items := make([]api.Item, 0, len(preview.Servers)+1)
	for _, entry := range preview.Servers {
		items = append(items, previewRow(entry))
	}
	if len(preview.Servers) == 0 {
		items = append(items, api.Item{ID: "nothing", Title: "Nothing to import", Subtitle: "The source lists no servers.", Icon: "info", Disabled: true})
	} else {
		save := withIcon(api.Run(refSaveImport, "Save", map[string]string{argToken: preview.Token}), "check")
		items = append(items, api.Item{
			ID: "save", Title: "Save " + countLabel(len(preview.Servers), "server"), Subtitle: "Writes mcp.json and approves what is listed above",
			Icon: "check", Primary: &save,
		})
	}
	view := api.ListView("Review MCP Servers", items...)
	view.Placeholder = "Search Servers"
	return view
}

func previewRow(entry api.ToolServerImportEntry) api.Item {
	subtitle := "Runs " + strings.TrimSpace(entry.Program+" "+strings.Join(entry.Args, " "))
	if strings.HasPrefix(entry.Program, "http") {
		subtitle = "Connects to " + entry.Program
	}
	var accessories []api.Accessory
	if entry.PlanError != "" {
		subtitle = entry.PlanError
		accessories = append(accessories, api.Accessory{Text: "Will not run", Tone: api.ToneDanger})
	}
	if entry.StandingGrant {
		accessories = append(accessories, api.Accessory{Text: "Unpinned", Tone: api.ToneWarning, Tooltip: standingGrantWarning})
	}
	if len(entry.NeedsValues) > 0 {
		accessories = append(accessories, api.Accessory{Text: "Needs " + countLabel(len(entry.NeedsValues), "value"), Tone: api.ToneWarning})
	}
	return api.Item{
		ID: "server:" + entry.ID, Title: entry.ID, Subtitle: subtitle, Icon: "server", Accessories: accessories,
		Detail: &api.Detail{Title: entry.ID, Text: previewDetail(entry)},
	}
}

func previewDetail(entry api.ToolServerImportEntry) string {
	lines := []string{fmt.Sprintf("From %q", entry.SourceKey)}
	if entry.Program != "" {
		lines = append(lines, "Runs: "+strings.TrimSpace(entry.Program+" "+strings.Join(entry.Args, " ")))
	}
	if entry.StandingGrant {
		lines = append(lines, standingGrantWarning)
	}
	for _, label := range entry.MovedSecrets {
		lines = append(lines, "Moves the literal secret of "+label+" to the keychain")
	}
	for _, reference := range entry.NeedsValues {
		lines = append(lines, "Needs a value for "+reference)
	}
	for _, tool := range entry.ProposedGrants {
		lines = append(lines, "Proposed grant (not applied): "+tool)
	}
	return strings.Join(lines, "\n")
}
