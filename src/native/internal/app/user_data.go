package app

import (
	"io"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/features/notes"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/store"
)

// openUserData wires the notes and snippets to the app's one store (opened with the directory's lease in
// attachServices), so only one instance writes; a second instance reads both features and writes nothing, and is
// told so. The store is flushed and closed when the app quits, after its windows have closed.
func (p *App) openUserData() {
	st := p.userStore
	if st == nil {
		logx.Default().Warn("notes and snippets are unavailable", logx.F{"reason": "the store did not open"})
		p.installFailureReporting(nil)
		return
	}
	if p.userReadOnly {
		logx.Default().Warn("notes and snippets open read-only", logx.F{})
	}
	p.notes = notes.New(st, searchClock, p.userReadOnly)
	importLegacyNotes(p.ports.FS, legacyNotesPath(p.goos), p.notes, store.Doc(st, legacyNotesMarkerFile, 1, func() legacyNotesMarker { return legacyNotesMarker{} }), searchClock.Now())
	p.legacySnips = loadLegacySnippets(st)
	p.legacyDictation = loadLegacyDictation(st)
	p.userNotices = st.Notices()
	mygo.App.OnQuit(func() { p.closeUserStoreAfterJobs(st) })
	p.installFailureReporting(st.InstallCrashFlush())
}

// closeUserStoreAfterJobs stops the background jobs before it closes the user store. Quit listeners run in the order
// they were added and the store is opened before the jobs start, so without this the jobs' final saves would reach a
// closed store.
func (p *App) closeUserStoreAfterJobs(st io.Closer) {
	if p.stopJobs != nil {
		p.stopJobs()
	}
	_ = st.Close()
}

// showUserDataNotices tells the user, without blocking, about notes or snippets that were set aside, and that
// this instance is read-only. It reads only the notices already queued.
func (p *App) showUserDataNotices() {
	if p.userReadOnly {
		p.Toast("Floating Notes and Snippets are open in another Nevermind window, so they are read-only here")
	}
	for {
		select {
		case notice, ok := <-p.userNotices:
			if !ok {
				return
			}
			if notice.Kind == store.Quarantined {
				p.Toast(quarantineToast(notice))
			}
		default:
			return
		}
	}
}
