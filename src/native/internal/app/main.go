// nvm-clone: Nevermind as a pure-Go MyGo app (native UI, no Node, no webview).
package app

import (
	"context"
	"github.com/pablopunk/nvm/native/internal/ai/quota"
	"github.com/pablopunk/nvm/native/internal/ext/menushost"
	"github.com/pablopunk/nvm/native/internal/ext/noticeactions"
	"github.com/pablopunk/nvm/native/internal/jobs/extjobs"
	"log"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pablopunk/nvm/native/internal/backend"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/pablopunk/nvm/native/internal/ai/builder"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend/auth"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/diag"
	"github.com/pablopunk/nvm/native/internal/diag/analytics"
	"github.com/pablopunk/nvm/native/internal/diag/timing"
	dictbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/dictation"
	snippetsbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/snippets"
	appfeat "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/features/calc"
	"github.com/pablopunk/nvm/native/internal/features/notes"
	"github.com/pablopunk/nvm/native/internal/features/screentext"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	settingsfeat "github.com/pablopunk/nvm/native/internal/features/settings"
	systemfeat "github.com/pablopunk/nvm/native/internal/features/system"
	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/menubar"
	"github.com/pablopunk/nvm/native/internal/menubar/extitems"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/palette/extwindow"
	"github.com/pablopunk/nvm/native/internal/palette/feedback"
	"github.com/pablopunk/nvm/native/internal/palette/widgetstrip"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/instance"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/portable"
	"github.com/pablopunk/nvm/native/internal/search/usage"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
	"github.com/pablopunk/nvm/native/internal/shortcuts/compositor"
	"github.com/pablopunk/nvm/native/internal/store"
	"github.com/pablopunk/nvm/native/internal/update"
	"github.com/pablopunk/nvm/native/internal/windowmgmt"
)

// The palette card is 720 by 470 DIPs (PLAN.md section 2), and its corners are the pane's radius.
const (
	width, height = 720, 470
	cornerRadius  = design.PaneRadius
)

// App is the whole app: the palette shell, the one window it draws in, and the feature state its views and
// providers read. The shell's methods are promoted, so features call Hide, Push and the rest on the App.
type App struct {
	commandSnapshots extview.CommandSnapshots
	*palette.Palette
	panel *mygo.Window
	// uiQueue is where onUI sends UI work: the main thread in the app (mainThreadUI), a queue a test drains in tests.
	uiQueue interface{ Update(fn func()) }
	S       *Settings
	// goos is the operating system whose labels and commands the app shows; the goldens pin the recorded one.
	goos string

	md   markdown.Options
	exts extensionHost
	// toolServers is the MCP servers host, built with the extension manager.
	toolServers toolServerRuntime
	// argumentAckWait overrides defaultArgumentRunAckWait in tests.
	argumentAckWait time.Duration
	// menubar is the app's own menu bar item; nil when the platform has no tray host. menubarJobs renders every
	// status item on its cadence, and menubarItems shows the items the extensions declare.
	menubar      *menubar.Item
	menubarJobs  *menubar.Scheduler
	menubarItems atomic.Pointer[extitems.Service]
	recorder     *diag.Recorder
	// analytics sends technical diagnostics when the consent switch is on; failures reports each safego failure
	// through the recorder and then to analytics.
	analytics          *analytics.Client
	commandTiming      *timing.Tracker
	failures           *analytics.FailureReporter
	updater            update.Updater
	updates            *update.Service
	updatesCtx         context.Context
	stopUpdates        context.CancelFunc
	appsvc             *appfeat.Services
	appCatalogRevision atomic.Uint64
	// systemSvc runs the OS commands and reads the places, panes and permissions; launchAtLogin is the sign-in start.
	systemSvc     *systemfeat.Services
	launchAtLogin settingsfeat.LaunchAtLogin
	// stopAppPoll stops the running-status poll while the palette is visible; nil when it is not running.
	stopAppPoll func()
	clip        *clipEngine
	// quotas are the model-call counts by owner, shared by the extensions and the picker's decisions.
	quotas *quota.Registry
	// background runs the host jobs and the extension triggers; nil until ready has started it.
	background *jobs.Scheduler
	// stopJobs stops the triggers and the scheduler once; the user store's quit runs it first, so the scheduler's
	// last saves land before the store closes.
	stopJobs       func()
	shortcutMgr    *shortcuts.Manager
	aliasList      *shortcuts.Aliases
	github         *githubProbe
	shortcutTitles shortcutTitles
	// globalShortcuts is the extension commands the shortcut manager binds and runs by key. The UI thread owns it.
	globalShortcuts        globalShortcutTable
	legacySnips            []snippetsbuiltin.Snippet
	legacyDictation        dictbuiltin.Legacy
	notes                  *notes.Store
	files                  *fileService
	chats                  *chat.Service
	builder                *builder.Workshop
	builderLearning        atomic.Pointer[builderLearningRuntime]
	builderLearningStopped atomic.Bool
	builderLearningSeen    map[string]int
	builderLearningEpoch   map[string]uint64
	builderLearningOrder   []string
	learn                  *usage.Learner
	history                *palette.QueryHistory

	ports   platform.Ports
	account *auth.Session
	// backendReport is the last compatibility report the active backend gave; the status row reads it.
	backendReport atomic.Pointer[backend.CompatReport]
	store         *store.Store
	rates         *store.Collection[rateDocument]
	// machinePalette is this machine's palette hotkey, kept out of the synced config.json.
	machinePalette *store.Collection[shortcuts.MachinePaletteDocument]
	// rateCache keeps the exchange rates of the calculator built-in in rates.json; zone is where its calendar answers
	// are computed (nil means the machine's zone).
	rateCache calc.RateCache
	zone      *time.Location
	menuOS    string // the platform the menu bar draws its rows for; empty means the platform the app runs on
	compat    compatibility

	// popovers are the menu bar popovers, by item; each keeps its palette until its item goes.
	popovers map[string]*menuPopover
	// otherPalettes are the palettes of the popovers and extension windows, which redrawPalettes redraws with the main one.
	otherPalettes paletteSet

	// visibility holds which extensions show their menu bar items.
	visibility menuBarVisibility

	// userStore holds the notes and snippets, whose notices arrive on userNotices.
	userStore    *store.Store
	userNotices  <-chan store.Notice
	userReadOnly bool
	// noticeActions remembers what a click on an extension's notification runs; see noticeActionBook.
	noticeActions *noticeactions.Book
	// schedules keeps the recurring runs extensions register; nil without a writable user store or a scheduler.
	schedules *extjobs.ScheduleBook
	// sharedConfig is config.json in the folder 1.x shares: the palette shortcut, shortcuts, the diagnostics switch and the
	// update channel live there.
	sharedConfig *portable.Store
	// hyper is the Hyper key config.json holds, read on first use; nil until then. saveHyperKey keeps it in step.
	hyper    *string
	quitting bool
	// extCalls counts the extension calls the palette has in flight, so goldens and tests can wait for them.
	extCalls   sync.WaitGroup
	extWindows *extwindow.Manager
	// launchShown records that the palette opened at launch because its shortcut could not be bound.
	launchShown bool

	windows     *windowmgmt.Service
	windowFocus windowSummon
	menus       *menushost.Adapter
	menuCancel  context.CancelFunc
	pasteLeases *leasedPaster
	aiWarm      *aiWarmup
	// selectionSummons records the app each summon opened over (selection_source.go); selectionEngine is the one
	// selection reader Fix with AI, the extension API and read_selection share (extension_selection.go).
	selectionSummons     *selection.Summons
	selectionSummonsOnce sync.Once
	selectionEngine      *selection.Engine
	selectionEngineOnce  sync.Once
	// screenTextSummons records the window each summon opened over (screen_source.go).
	screenTextSummons *screentext.Summons
	screenSummonsOnce sync.Once
	// contextHeld keeps the text and pictures captured for a chat about what the user looks at (context_holds.go).
	contextHeld contextHolds
	// paletteRuns counts the extension runs the palette started that have not returned. A window call made meanwhile acts
	// on the window the palette was summoned from, as the palette's own commands did; the palette hides before the call.
	paletteRuns atomic.Int32
	// dictation is the extensions' dictation engine, created on first use.
	dictation *extensionDictation
	// aiPanel is the AI indicator, created on first use.
	aiPanel *aiIndicator
	// hud shows what an action did while the palette is hidden; hudWindow is its panel, created on first use.
	hud       *feedback.HUD
	hudWindow *mygo.Window
	// extIndicators draws extension indicators on aiPanel, created on first use by the extension host.
	extIndicators *extensionIndicators
	// rootRows keeps each extension's root rows, so an InvalidateRoot refresh asks only the extension that asked.
	rootRows rootRowCache
	// extensionStateRefresh runs the redraw of extension state once for a burst of state changes.
	extensionStateRefresh   coalescer
	extensionCommandRefresh coalescer
	// compositor keeps the Hyprland module in step with the shortcuts; compositorSync coalesces its updates.
	compositor     *compositor.Service
	compositorSync syncRunner
	configRefresh  coalescer
	// compositorReported remembers the problem last shown, so one problem is shown once.
	compositorReported problemReporter
	// compositorReady turns on once startup knows which actions can run; sync requests before that are the startup's job.
	compositorReady atomic.Bool
	// userBindsPalette says the user's own Hyprland config opens the palette. The UI thread owns it.
	userBindsPalette bool
	// widgets are the cards of the root's widget strip.
	widgets     *widgetstrip.Host
	widgetsOnce sync.Once
	// widgetLayout is which extensions show widgets and in what order, as stored.
	widgetLayout *widgetstrip.Layout
}

// newPalette builds the shell over the app's root view. The window is attached by ready; the goldens render
// without one. A learner and a history that nothing persists are used when the caller set none.
func (p *App) newPalette(clock platform.Clock, synchronous bool) {
	if p.learn == nil {
		p.learn = usage.NewMemory(clock)
	}
	if p.history == nil {
		p.history = palette.NewQueryHistory(nil, nil)
	}
	p.Palette = palette.New(palette.Options{
		Root:         p.rootView(),
		Clock:        clock,
		Synchronous:  synchronous,
		Position:     p.placementOption(),
		Focus:        p.focusOption(),
		Icon:         p.fileIcon,
		AskAI:        p.askAI,
		OnShow:       p.onPaletteShown,
		OnPresented:  p.recordPalettePresentation,
		OnNavigation: p.recordPaletteNavigation,
		OnHiding:     p.endSummon,
		OnHide:       p.onPaletteHide,
		History:      p.history,
		Learner:      p.learn,
		DragRow:      p.dragRow,
		Feedback:     p.showPaletteFeedback,
		Resize:       p.resizePalette,
	})
}

// resizePalette sizes the palette window for the presentation it shows: the split beside a builder's preview, a side
// preview, or the default size (palette.Options.Resize).
func (p *App) resizePalette(width, height int) {
	if p.panel != nil {
		p.panel.SetSize(width, height)
	}
}

// position places the window on the work area of the display under the pointer. It is nil on a session that
// does not let clients place their windows, and the compositor keeps the window where it puts it.
func (p *App) position(w, h int) (int, int) {
	screens := p.ports.Screens
	d := screens.NearestDisplay(screens.CursorPoint())
	return palette.PlaceOnWorkArea(d.WorkArea, w, h)
}

func (p *App) placementOption() func(w, h int) (int, int) {
	if !p.ports.Capabilities.Supported(platform.CapabilityWindowPlacement) {
		return nil
	}
	return p.position
}

func (p *App) ready() {
	p.S = loadSettings()
	ports := p.appPorts()
	p.openDiagnostics(ports)
	p.attachServices(ports, runtime.GOOS, dataDir(), nil)
	p.recoverDictationMute()
	p.attachMenus(ports.Helper)
	p.attachWindows()
	p.attachExtensionWindows()
	p.attachDeepLinks()
	p.clip = p.openClipboard()
	p.openUserData()
	p.attachUpdater()
	mygo.App.OnBeforeQuit(p.beginQuit)
	mygo.App.OnWillQuit(p.closeMenubarItems)
	p.startAppServices()
	p.attachChats()
	p.attachReplyLinks()
	notices := p.openLearning()
	p.newPalette(searchClock, false)
	p.showLearningNotices(notices)
	p.showUserDataNotices()

	p.panel = mygo.NewWindow(mygo.WindowOptions{
		Title: "Nevermind", Panel: true, Hidden: true, Frameless: true, Transparent: true,
		Vibrancy: paletteWindowAppearance().Vibrancy, CornerRadius: cornerRadius,
		Width: width, Height: height, DisableResize: true, Content: ui.View(p.View),
	})
	p.panel.SetActiveAppearance(paletteWindowAppearance().ActiveAppearance)
	p.Attach(p.panel)
	p.panel.OnClose(p.hidePanelUnlessQuitting)
	p.panel.OnBlur(p.DismissOnBlur)
	mygo.App.OnDidResignActive(func() { p.panel.Update(p.DismissOnBlur) })

	p.startShortcuts()
	p.shortcutsManager()
	p.startJobs()
	p.followClipboardHistoryOnItsPage()
	go p.startExtensions()
	p.startCompositorSync()
	p.setUpMenubar()
	p.syncCompatibilityAccount()
	p.runMenubarScheduler()
	p.startFiles()
	p.clearScreenReadResidue()
	p.serveActionCommands()
	log.Println("ready")
}

// mainThreadUI is the app's UI queue: work runs on the main thread once the app is ready, in the order it was queued,
// and the palettes read the host state they show again after it.
type mainThreadUI struct{ app *App }

func (m mainThreadUI) Update(fn func()) {
	mygo.App.WhenReady(func() {
		fn()
		m.app.redrawPalettes()
	})
}

// searchClock measures the search budgets of the running app.
var searchClock = real.NewClock()

func Run() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	p := &App{}
	p.uiQueue = mainThreadUI{app: p}
	mygo.App.SetName("Nevermind")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if slices.Contains(args, instance.BackgroundFlag) {
			return // a background start for the action command line lost the race to this instance
		}
		p.panel.Update(func() {
			p.Show()
			p.receiveSecondInstanceLink(args)
		})
	})
	mygo.App.WhenReady(p.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
