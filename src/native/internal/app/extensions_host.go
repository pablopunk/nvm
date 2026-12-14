package app

import (
	"context"
	"fmt"
	"github.com/pablopunk/nvm/native/internal/ai/quota"
	"github.com/pablopunk/nvm/native/internal/platform/folders"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/ai/extai"
	"github.com/pablopunk/nvm/native/internal/diag/timing"
	"github.com/pablopunk/nvm/native/internal/ext/enablement"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/features/notes"
	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
	"github.com/pablopunk/nvm/native/internal/store"
	"github.com/pablopunk/nvm/native/internal/windowmgmt"
)

// extensionHost holds the extension manager once it has started. The manager is built off the first-paint path
// and published atomically, so searches read nil until it exists and then the live manager.
type extensionHost struct {
	mgr atomic.Pointer[manager.Manager]
	// settled closes once loading the extensions has finished, whether or not it worked.
	settled settledSignal
}

// settledSignal is a channel closed once, created on first use.
type settledSignal struct {
	create, close sync.Once
	ch            chan struct{}
}

func (s *settledSignal) channel() chan struct{} {
	s.create.Do(func() { s.ch = make(chan struct{}) })
	return s.ch
}

func (s *settledSignal) wait() <-chan struct{} { return s.channel() }

func (s *settledSignal) settle() {
	ch := s.channel()
	s.close.Do(func() { close(ch) })
}

// extensionManager returns the running manager, or nil while extensions are still loading.
func (p *App) extensionManager() *manager.Manager {
	return p.exts.mgr.Load()
}

// startExtensions builds the manager from the extensions folder and publishes it. It runs on its own goroutine:
// scanning the folder and starting enabled children never waits the palette's first paint.
func (p *App) startExtensions() {
	defer p.exts.settled.settle()
	m, err := p.newExtensionManager()
	if err != nil {
		log.Println("extensions:", err)
		return
	}
	p.exts.mgr.Store(m)
	p.restoreExtensionWindows(m)
	log.Printf("extensions: %d installed", len(m.List()))
}

// newExtensionManager builds the manager over the app's one port set, so extensions see the same capabilities and
// system port as the palette does (the automation build swaps both in appPorts).
func (p *App) newExtensionManager() (*manager.Manager, error) {
	ports := p.ports
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	state, err := store.Open(ports.FS, ports.Clock, filepath.Join(dataDir(), "extension-state"))
	if err != nil {
		return nil, err
	}
	mygo.App.OnQuit(closeStoreOnQuit(state))
	textReader := ocr.New(ocr.Deps{Text: ports.Text, Capture: ports.Capture, FS: ports.FS, TempDir: screenReadDir()})
	selections := p.extensionSelection()
	return manager.New(manager.Ports{
		Files:              ports.FS,
		FilePictures:       ports.FilePictures,
		PrepareFilePicture: p.prepareFilePicture,
		FileIndex:          fileIndexPort{p: p},
		Clock:              ports.Clock,
		Worker:             real.NewWorker(),
		Processes:          ports.Processes,
		Keychain:           ports.Keychain,
		Network:            ports.PublicHTTP,
		Clipboard:          ports.Clipboard,
		Logs:               logx.Default(),

		Shell:           ports.Shell,
		Commands:        ports.Commands,
		Capabilities:    ports.Capabilities,
		OS:              p.goos,
		Windows:         p.extensionWindows(),
		Desktops:        ports.Desktops,
		SystemCommands:  p.systemSvc,
		Frontmost:       ports.Windows,
		Menus:           p.menuPort(),
		Notifier:        ports.Notifier,
		NoticeActions:   p.noticeActionBookPort(),
		Shortcuts:       p.extensionShortcuts(),
		ShortcutEditor:  p.extensionShortcutEditor(),
		AliasEditor:     p.extensionAliasEditor(),
		Preferences:     p.extensionPreferenceEditor(),
		Tools:           p.extensionAITools(),
		Permissions:     permissionSurface{p: p},
		Updates:         updatesSurface{p: p},
		Diagnostics:     diagnosticsSurface{p: p},
		Jobs:            jobsSurface{p: p},
		Schedules:       schedulesSurface{p: p},
		Extensions:      p.extensionsEditor(),
		Account:         extensionAccount{p: p},
		OCR:             textReader,
		AI:              p.extensionAI(textReader),
		Chats:           extensionChats{p: p},
		Builder:         extensionBuilder{p: p},
		Learnings:       extensionLearnings{p: p},
		ToolServers:     p.toolServersPort(),
		HostOwnedPaths:  toolServerOwnedPaths(),
		History:         p.extensionHistory,
		ClipboardImages: p.extensionClipboardImages(),
		Confirm:         p.askExtensionConfirmation,
		Notify:          p.notifyExtensionFailure,
		SettingsPanes:   p.systemSettingsPanes,
		Places:          p.systemPlaces,
		Indicators:      p.extensionIndicators(),
		Selection:       selections,
		Paste:           selections,
		Apps:            p.appsvc,
		Dictation:       p.dictationEngine(),
		Cameras:         ports.Cameras,
		Notes:           p.extensionNotes,
	}, extensionsDir(), enablement.OpenSynced(state, p.sharedConfig), manager.Options{
		Executable:      exe,
		DataRoot:        filepath.Join(dataDir(), "extension-data"),
		Home:            userHomeDir(),
		MenuBarRefresh:  p.refreshMenuBar,
		RootRefresh:     p.refreshRootRows,
		ResidentLimit:   extensionResidentLimit,
		Rename:          p.renameExtensionItself,
		ViewsInvalidate: p.invalidateExtensionViews,
		SearchRefresh:   func(_, query string) { p.RefreshSearch(query) },
		OnChange:        p.extensionsStateChanged,
		CommandsChange:  p.extensionCommandsChanged,
		BuiltInSettings: p.builtInSettingsStore,
		BuiltIns:        builtInExtensions(builtInInputs{MenusAvailable: p.menuPort() != nil, Rates: p.rateCache, Zone: p.zone, Clock: p.ports.Clock, EmojiSkinTone: p.S.EmojiSkinTone, Quicklinks: p.S.Quicklinks, Snippets: p.legacySnips, Dictation: p.legacyDictation, GuideDone: p.S.GuideDone, SearchEngine: p.S.Engine, Clipboard: p.clipboardOptions, WindowSettings: p.legacyWindowSettings()}),
		RunObserver:     extensionRunObserver(p.commandTiming),
		AIQuota:         p.aiQuotas(),
		LegacyStatePath: p.legacyStatePath(),
	})
}

func extensionRunObserver(tracker *timing.Tracker) manager.RunObserver {
	if tracker == nil {
		return nil
	}
	return timing.ExtensionRunObserver(tracker)
}

// aiQuotas is the app's model-call counts, one per owner: each extension, and the picker under its built-in id.
func (p *App) aiQuotas() *quota.Registry {
	if p.quotas == nil {
		p.quotas = quota.NewRegistry(p.ports.Clock, quota.CallsPerMinute)
	}
	return p.quotas
}

// extensionAI is the model call service extensions use. It shares the app's account and OCR, so a call made while
// signed out is refused the same way the palette's AI features refuse it.
func (p *App) extensionAI(textReader *ocr.Service) *extai.Service {
	return extai.New(extai.Deps{
		Client:    p.backendClient,
		Connected: p.signedIn,
		Account:   p.accountIdentity,
		Clock:     p.ports.Clock,
		Clipboard: p.ports.Clipboard,
		Files:     p.ports.FS,
		OCR:       textReader,
		Home:      userHomeDir(),
	})
}

// extensionWindows is the window engine as extensions see it. The engine is attached before extensions start.
func (p *App) extensionWindows() services.WindowEngine {
	if p.windows == nil {
		return nil
	}
	return windowmgmt.NewExtension(p.windows, p.extensionWindowInvocation)
}

// extensionShortcuts is the shortcut table as extensions read it; the manager exists before extensions start.
func (p *App) extensionShortcuts() services.ShortcutTable {
	return shortcuts.NewExtensionTable(p.shortcutsManager(), p.labeler, p.aliasStore())
}

// extensionShortcutEditor changes the user's shortcuts on the UI thread, for extensions and conversation programs that
// may write them. The menubar shows the palette shortcut, so it is redrawn after a change.
func (p *App) extensionShortcutEditor() services.ShortcutEditor {
	table := shortcuts.NewExtensionTable(p.shortcutsManager(), p.labeler, p.aliasStore())
	return shortcuts.NewExtensionEditor(table, p.onUI, p.refreshMenubarMenu)
}

// extensionHistory returns the clipboard history, or nil while the clipboard engine is not open.
// extensionNotes is the notes store the notes service answers from, or nil before the user's data is open.
func (p *App) extensionNotes() *notes.Store {
	return p.notes
}

func (p *App) extensionHistory() *clipboard.History {
	if p.clip == nil {
		return nil
	}
	return p.clip.history
}

// extensionsStateChanged redraws the views that show extension state when they are on top: the Extensions list, so a
// child that finishes starting shows as Running, and the root, so its rows appear without a new query. It also asks
// the menu bar to reconcile its items with the new state. Starting every child makes a burst of changes, so the redraw
// runs once for the burst; it runs on the UI thread, and it reads the state as it is then.
func (p *App) extensionsStateChanged() {
	p.extensionStateRefresh.request(p.onUI, p.redrawExtensionState)
}

// extensionResidentLimit is the memory at which the host stops one extension, so a runaway one cannot take the machine
// with it. A typical extension uses about 45 MB.
const extensionResidentLimit = 1 << 30

func (p *App) extensionCommandsChanged() {
	p.extensionCommandRefresh.request(p.onUI, func() {
		p.refreshGlobalShortcuts()
		p.requestCompositorSync()
		p.ForgetCachedResults(isExtensionStateView)
		p.RefreshTop(isExtensionStateView)
	})
}

func (p *App) redrawExtensionState() {
	p.rootRows.reset()
	p.ForgetCachedResults(isExtensionStateView)
	p.refreshGlobalShortcuts()
	p.requestCompositorSync() // turning an extension on or off changes which of its shortcuts can run
	p.RefreshTop(isExtensionStateView)
	p.syncMenuBarItems()
}

// isExtensionStateView is true for the root and the Extensions list, the two views whose rows come from extension state.
func isExtensionStateView(v *palette.View) bool {
	return v.Title == extensionsViewTitle || v.Title == rootViewTitle
}

// refreshRootRows runs the root's rows again when the root is on top and shown, and asks only the extension that called.
// An extension's InvalidateRoot call arrives on the child's exchange goroutine, and RefreshTop is safe from any
// goroutine, so the call does not wait.
func (p *App) refreshRootRows(extensionID string) {
	if m := p.extensionManager(); m != nil {
		m.InvalidateCommands(extensionID)
	}
	p.rootRows.markPending(extensionID)
	p.RefreshTop(isRootView)
}

// forgetRootRowsOf drops the root rows extension id showed and every remembered root snapshot, then refreshes the root.
// A setting that hides an extension's rows uses it, so neither going back to the root nor reopening the palette shows
// the hidden rows first.
func (p *App) forgetRootRowsOf(extensionID string) {
	p.rootRows.forget(extensionID)
	p.onUI(func() {
		if p.Palette != nil {
			p.ForgetCachedResults(isRootView)
		}
		p.RefreshTop(isRootView)
	})
}

// isRootView is true for the palette's first level.
func isRootView(v *palette.View) bool {
	return v.Title == rootViewTitle
}

// questionPresenter is the part of the palette a host question needs: it shows the palette when it is hidden, puts
// the question on top, and takes the question away again.
type questionPresenter interface {
	Visible() bool
	Show()
	Hide()
	Push(v any)
	PopIf(v *palette.View) bool
}

// askExtensionConfirmation puts a destructive extension call's question on the palette and waits for the answer. It
// runs on the extension's goroutine; every palette change happens on the UI thread.
func (p *App) askExtensionConfirmation(ctx context.Context, question services.Question) (bool, error) {
	return awaitQuestion(ctx, p.onUI, p, question)
}

// awaitQuestion shows question above the palette's current page and returns the answer. A hidden palette is shown for
// the question and hidden again afterwards; a visible one keeps its page. A question whose context ends, such as a
// stopped extension, is taken off the palette and refused.
func awaitQuestion(ctx context.Context, onUI func(func()), pal questionPresenter, question services.Question) (bool, error) {
	answers := make(chan bool, 1)
	detail := questionDetail(question)
	var view *palette.View
	var wasVisible bool
	onUI(func() {
		wasVisible = pal.Visible()
		if !wasVisible {
			pal.Show()
		}
		view = palette.DecideCovering(question.Action, detail, question.Covers, func(confirmed bool) { answers <- confirmed })
		pal.Push(view)
	})
	restore := func() {
		onUI(func() {
			if !wasVisible && pal.Visible() {
				pal.Hide()
			}
		})
	}
	select {
	case confirmed := <-answers:
		restore()
		return confirmed, nil
	case <-ctx.Done():
		onUI(func() { pal.PopIf(view) })
		restore()
		return false, ctx.Err()
	}
}

// questionDetail names the extension that asked and what the user may lose: the question's own warning, or that the
// change cannot be undone.
func questionDetail(question services.Question) string {
	warning := question.Detail
	if warning == "" {
		warning = "This cannot be undone."
	}
	return fmt.Sprintf("Requested by %s. %s", question.Extension, warning)
}

// userHomeDir is the folder a leading "~" in extension shell arguments stands for. Empty when the system has none.
func userHomeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

// extensionsDir is the shared folder of extensions: one folder per Go extension, named after its id, beside the
// Electron app's TypeScript files. It is the folder the Electron app uses on every platform, so the two apps read
// the same extensions. docs/extension-api.md section 24 states the layout.
func extensionsDir() string {
	d := filepath.Join(sharedDir(), folders.ExtensionsName)
	_ = os.MkdirAll(d, 0o755)
	return d
}

// prepareFilePicture makes a file's grid picture ahead of time, once the file service is up.
func (p *App) prepareFilePicture(path string) {
	if p.files != nil {
		p.files.prepareGridPicture(path)
	}
}

// reconcileExtensionEnablement picks up enabled choices another machine synced into config.json while the app ran.
// It runs after the palette shows, off the UI thread, so reading the file never delays the first paint.
func (p *App) reconcileExtensionEnablement() {
	m := p.exts.mgr.Load()
	if m == nil {
		return
	}
	safego.Go("extensions.reconcile-enablement", func(context.Context) {
		if m.ReconcileEnablement() {
			p.extensionCommandsChanged()
			p.extensionsStateChanged()
		}
	})
}
