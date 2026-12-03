package extview

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// toolServerOnlyForBuiltIns is the refusal of an MCP server credential or config action from a folder extension.
const toolServerOnlyForBuiltIns = "Only built-in extensions can ask for MCP server credentials or config"

// toolServerOperation is a host-owned MCP server action. The host takes the credential or config itself, so it runs
// only for built-in extensions; any other extension's row shows the refusal.
func (s *Session) toolServerOperation(action api.Action, title string) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) {
		if !api.IsBuiltInID(s.extID) {
			h.Toast(toolServerOnlyForBuiltIns)
			return
		}
		switch {
		case action.Kind == api.ActionToolServerCredential && action.Credential != nil && s.deps.ToolServerCredential != nil:
			s.deps.ToolServerCredential(h, s.extID, *action.Credential)
		case action.Kind == api.ActionToolServerConfig && s.deps.ToolServerConfig != nil:
			s.deps.ToolServerConfig(h, s.extID, action)
		default:
			h.Toast(unavailableMessage)
		}
	}}
}

// HostEditor is an editor page whose text only submit receives, on the host: no extension handler, draft or log sees
// it. Command-Enter submits; leaving drops the text.
func HostEditor(deps Deps, extID, title, text, placeholder string, submit func(h search.Host, text string)) *palette.View {
	ed := newEditorState(NewSession(deps, extID, api.View{}), title, text, placeholder, false)
	ed.submitFn = submit
	return ed.page
}
