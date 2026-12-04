package app

import (
	"context"
	"maps"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Placeholders of the host's MCP server config editors.
const (
	addServerPlaceholder   = "npx -y @modelcontextprotocol/server-memory@2025.1.1 or https://mcp.example.com/mcp"
	pasteServerPlaceholder = `{"mcpServers": {}}`
)

// openToolServerConfig is the host-owned config action: an editor whose text, which may hold credentials, only the
// host reads. Add and paste preview it and hand the built-in the held preview's token; edit saves the entry.
func (p *App) openToolServerConfig(h search.Host, extID string, action api.Action) {
	if !api.IsBuiltInID(extID) {
		h.Toast(toolServerBuiltInOnly)
		return
	}
	host, m := p.toolServerHost(), p.extensionManager()
	if host == nil || m == nil {
		h.Toast("MCP servers are not available in this build")
		return
	}
	deps := p.extensionViewDeps(m)
	switch action.Op {
	case api.ToolServerConfigEdit:
		entry, err := host.Entry(action.Target)
		if err != nil {
			h.Toast(err.Error())
			return
		}
		h.Push(extview.HostEditor(deps, extID, "Edit "+action.Target, entry, "", func(h search.Host, text string) {
			p.saveToolServerEntry(h, host, action.Target, text)
		}))
	case api.ToolServerConfigAdd, api.ToolServerConfigPaste:
		placeholder := addServerPlaceholder
		if action.Op == api.ToolServerConfigPaste {
			placeholder = pasteServerPlaceholder
		}
		h.Push(extview.HostEditor(deps, extID, action.Title, "", placeholder, func(h search.Host, text string) {
			p.previewToolServerConfig(h, host, extID, action, text)
		}))
	default:
		h.Toast("This action is not available yet")
	}
}

func (p *App) saveToolServerEntry(h search.Host, host *toolservers.Host, serverID, text string) {
	stillShown := editorStillShown(h)
	go func() {
		err := host.ReplaceEntry(context.Background(), serverID, text)
		p.onUI(func() {
			if !stillShown() {
				return
			}
			if err != nil {
				h.Toast("Not saved: " + err.Error())
				return
			}
			h.Toast("Saved " + serverID)
			h.Pop()
		})
	}()
}

// previewToolServerConfig holds the preview of what was typed or pasted and shows the built-in's preview of it in
// place of the editor.
func (p *App) previewToolServerConfig(h search.Host, host *toolservers.Host, extID string, action api.Action, text string) {
	stillShown := editorStillShown(h)
	go func() {
		data := []byte(text)
		var err error
		if action.Op == api.ToolServerConfigAdd {
			data, err = toolservers.AddedServerJSON(text)
		}
		var token string
		if err == nil {
			token, _, err = host.PreviewImportData(context.Background(), toolservers.ImportPasted, data)
		}
		p.onUI(func() {
			if !stillShown() {
				return
			}
			if err != nil {
				h.Toast(err.Error())
				return
			}
			h.Pop()
			p.showHeldToolServerPreview(h, extID, *action.Ref, token)
		})
	}()
}

// showHeldToolServerPreview runs the built-in's preview action with the token and shows the view it returns.
func (p *App) showHeldToolServerPreview(h search.Host, extID string, ref api.ActionRef, token string) {
	m := p.extensionManager()
	if m == nil {
		return
	}
	args := maps.Clone(ref.Args)
	if args == nil {
		args = map[string]string{}
	}
	args["token"] = token
	ctx, cancel := context.WithTimeout(context.Background(), builtInPageTimeout)
	defer cancel()
	result, failure, err := m.Run(ctx, extID, api.Invocation{Ref: api.ActionRef{ID: ref.ID, Args: args}})
	if err != nil || failure != nil || result.View == nil {
		h.Toast("The preview could not be shown")
		return
	}
	h.Push(p.openBuiltInSession(extview.NewSession(p.extensionViewDeps(m), extID, *result.View, result.SnapshotEvidence)))
}

// editorStillShown returns a probe, taken when the editor submits, that reports whether that editor is still the page
// shown. A completion that arrives after Escape or another navigation must not pop or push anything.
func editorStillShown(h search.Host) func() bool {
	if loading, ok := h.(search.ActionLoadingHost); ok {
		return loading.BeginAction()
	}
	return func() bool { return true }
}
