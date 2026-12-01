package app

import (
	dictbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/dictation"
	"github.com/pablopunk/nvm/native/internal/logx"
)

// signOutWatch remembers whether the account was signed in, so an account change can tell a sign-out apart.
type signOutWatch struct {
	signedIn bool
}

// signedOut records the account's state now and reports whether it just went from signed in to signed out.
func (w *signOutWatch) signedOut(signedIn bool) bool {
	was := w.signedIn
	w.signedIn = signedIn
	return was && !signedIn
}

// turnOffDictationCleanupOnSignOut saves Dictation's AI cleaning off when the account signs out, since it needs an
// account that can use AI. Signing in again leaves it off until the user turns it on. It runs on the UI thread, which
// owns the settings' values.
func (p *App) turnOffDictationCleanupOnSignOut() {
	if !p.accountWatch.signedOut(p.signedIn()) {
		return
	}
	m := p.extensionManager()
	if m == nil {
		return
	}
	if err := m.WriteSetting(dictbuiltin.ID, dictbuiltin.SettingCleanup, false); err != nil {
		logx.Default().Warn("dictation.cleanup_off_on_sign_out.failed", logx.F{"error": err.Error()})
		return
	}
	p.preferenceChanged(dictbuiltin.ID)
}
