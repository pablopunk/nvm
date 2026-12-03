package extview

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// pasteOperation sends a paste or typing action to the app in front. The palette hides first, and the services of the
// extension perform it, so the capabilities the extension declared apply. The HUD reports the outcome.
func (s *Session) pasteOperation(action api.Action, title string) search.Action {
	dismiss := search.DismissAuto
	if action.Paste != nil && action.Paste.KeepPaletteOpen {
		dismiss = search.DismissNever
	}
	return search.Action{Title: title, Dismiss: dismiss, Run: func(h search.Host) {
		if s.deps.Paste == nil {
			h.Toast(unavailableMessage)
			return
		}
		s.deps.Paste(h, s.extID, action)
	}}
}

// hostOperation is a declarative action the host performs itself. It runs through the route, so a Confirmation asks
// first, as it does for a run action.
func (s *Session) hostOperation(action api.Action, title string) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) {
		s.runRoute(h, route{extID: s.extID, action: action, identity: s.installationIdentity})
	}}
}
