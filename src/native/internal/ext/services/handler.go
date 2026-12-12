// Package services is the host side of the context services an extension calls: storage, secrets, settings,
// logs, text and network. The child sends each call over the protocol; the Handler of one extension answers it
// with that extension's namespace, its declared capabilities and its quotas. Nothing here takes an extension id
// from the call, so one extension cannot name another's data.
//
// Layer: ext. The package imports api, protocol, store, logx, features/calc, ai/extai, ai/quota, platform and the standard library.
package services

import (
	"context"
	"encoding/json"
	"github.com/pablopunk/nvm/native/internal/ext/bundled"
	systemfeat "github.com/pablopunk/nvm/native/internal/features/system"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/pablopunk/nvm/native/internal/ai/extai"
	aiquota "github.com/pablopunk/nvm/native/internal/ai/quota"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/grants"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/features/notes"
	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/store"
)

// errHandlerClosed answers calls made after Close.
var errHandlerClosed = unavailable("this extension's services are closed")

// Deps are the ports the services use. Keychain, Network and Clipboard may be nil: the services that need them
// then answer unavailable, and nothing falls back to plaintext.
type Deps struct {
	Files platform.FS
	// FilePictures draws a picture of any file where the platform can. Nil limits pictures to images.
	FilePictures platform.FilePictures
	// PrepareFilePicture makes the picture of a file ahead of time and returns at once. Nil makes none.
	PrepareFilePicture func(path string)
	Clock              platform.Clock
	// DataRoot holds one folder per extension, named after its id. Each folder is that extension's store.
	DataRoot string
	Keychain platform.Keychain
	// Network must be the public-address port: extensions never reach private or loopback addresses through it.
	Network   platform.HTTP
	Clipboard platform.Clipboard
	// Logs receives extension records. Nil means the process logger.
	Logs *logx.Logger
	// OS is the host's operating system name, reported by the system service.
	OS string
	// SettingsPanes lists the System Settings panes the host can open. Nil means the host offers none.
	SettingsPanes func() []api.SettingsPane
	// Places lists the standard folders of the home folder the palette opens. Nil means the host offers none.
	Places func() []api.Place
	// Capabilities are the host's platform capabilities; the system service and the OCR service read them.
	Capabilities platform.Capabilities
	// Shell opens paths and links, lists and launches apps and reads app icons. Nil answers unavailable.
	Shell platform.Shell
	// Commands runs the programs and scripts of the shell service. Nil answers unavailable.
	Commands platform.Commands
	// Home is the user's home folder, which a leading "~" in a shell argument stands for. Empty leaves "~" as it is.
	Home string
	// HostProgram marks the services of the built-in AI's program, whose gate asks the user with the exact effect. Only
	// they move files or move them to the Trash; an extension's services refuse both whatever it declares.
	HostProgram bool
	// Windows lists and places windows through the window engine. Nil answers unavailable.
	Windows WindowEngine
	// Desktops switches workspaces; nil means this operation is unsupported.
	Desktops       platform.DesktopSwitcher
	SystemCommands *systemfeat.Services
	// Frontmost names the app in front. Nil answers unavailable.
	Frontmost FrontmostSource
	// Permissions reads and acts on the OS permissions. Nil lists none and answers unavailable.
	Permissions PermissionSurface
	// Updates reads the state of the app's updater. Nil answers unavailable.
	Updates UpdateSurface
	// Diagnostics reads the support records and files problem reports. Nil keeps none and answers unavailable.
	Diagnostics DiagnosticsSurface
	// Displays holds the display text the built-ins publish for their settings. Nil answers unavailable.
	Displays *SharedDisplays
	// Jobs lists the background jobs and runs or changes them. Nil answers unavailable.
	Jobs JobsSurface
	// Extensions lists the installed extensions and turns them off or opens their review. Nil answers unavailable.
	Extensions ExtensionsEditor
	// Preferences reads and changes the declared settings of every extension. Nil answers unavailable.
	Preferences PreferenceEditor
	// Tools lists and runs the AI tools enabled extensions declare. Nil answers unavailable.
	Tools AIToolHost
	// Notifier shows operating-system notifications. Nil answers unavailable.
	Notifier platform.Notifier
	// Shortcuts reads the shortcut table, ShortcutEditor changes it and AliasEditor changes the aliases. Nil answers
	// unavailable.
	Shortcuts      ShortcutTable
	ShortcutEditor ShortcutEditor
	AliasEditor    AliasEditor
	// Account reads the signed-in state of the palette's account. Nil answers unavailable.
	Account AccountState
	// Indicators draws the passive indicators. Nil answers unavailable.
	Indicators IndicatorSurface
	// RunScheduled runs the handler of a one-shot run the extension scheduled, when it is due. Nil drops the run.
	RunScheduled func(extID string, inv api.Invocation)
	// CommandDeclared reports whether the extension's last known commands include commandID, and whether they are
	// known at all, so a notification action names only a declared command. Nil knows no commands.
	CommandDeclared func(extensionID, commandID string) (declared, known bool)
	// Selection reads, replaces and undoes the selected text of the summoned app. Nil answers unavailable.
	Selection SelectionEngine
	// Paste puts content on the clipboard, pastes it and types text into the app in front. Nil answers unavailable.
	Paste PasteEngine
	// Apps quits, force quits, hides and reports the running state of the indexed apps. Nil answers unavailable.
	Apps  AppLifecycle
	Menus MenuPort
	// FileIndex is the host's file index, which the files service reads. Nil answers the index calls with nothing.
	FileIndex FileIndex
	// OCR reads text from images and the screen. Nil answers unavailable.
	OCR *ocr.Service
	// Dictation records speech and returns the hosted transcript. Nil answers unavailable.
	Dictation DictationEngine
	Cameras   platform.Cameras // nil answers unavailable
	// History returns the clipboard history, or nil while it is still starting.
	History func() *clipboard.History
	// Bundles reads the datasets the app ships. Nil answers unavailable.
	Bundles *bundled.Store
	// ClipboardImages makes files and thumbnails of clipboard pictures. Nil leaves image handles out of the results.
	ClipboardImages ClipboardImages
	// Notes returns the notes store, or nil while it is not open. The notes service answers unavailable until then.
	Notes func() *notes.Store
	// Confirm asks the user before a destructive call runs. Nil refuses destructive calls.
	Confirm ConfirmFunc
	// AI makes the model calls of ctx.AI. Nil answers unavailable.
	AI *extai.Service
	// Chats reads the host's chats for ctx.AI().Chats(). Nil answers unavailable.
	Chats ChatReader
	// Builder serves ctx.AIBuilder and ctx.Ownership to built-in extensions. Nil answers unavailable.
	Builder BuilderPort
	// Learnings serves ctx.Learnings to built-in extensions. Nil answers unavailable.
	Learnings LearningsPort
	// ToolServers serves ctx.ToolServers to built-in extensions and ctx.MCPTools to extensions that declare mcp. Nil
	// answers unavailable.
	ToolServers *ToolServersPort
	// HostOwnedPaths are files and folders no extension file operation may write, move or trash, such as mcp.json and
	// the MCP servers' records.
	HostOwnedPaths []string
	// Schedules keeps the recurring runs extensions register and runs them as jobs. Nil answers unavailable.
	Schedules SchedulesSurface
	// NoticeActions keeps the actions of clickable notifications. Nil answers unavailable to a notification with one.
	NoticeActions NoticeActions
	// Notify shows a failure the user must see, such as a refused AppleScript. Nil leaves it to the log.
	Notify NotifyFunc
	// AIQuota shares each extension's model-call count with the app's other callers of the same owner. Nil counts
	// each extension alone.
	AIQuota *aiquota.Registry
	// MenuBarRefresh asks the host to re-render the menu bar items of one extension. It must not block: the call
	// returns before the items change. Nil makes the request a no-op.
	MenuBarRefresh func(extensionID string)
	// RootRefresh asks the host to run the root's rows again. It must not block, as MenuBarRefresh. Nil makes the
	// request a no-op.
	RootRefresh func(extensionID string)
	// ViewsInvalidate drops the extension's data-source snapshots and refreshes its visible view. It must not block. Nil
	// makes the call a no-op.
	ViewsInvalidate func(extensionID string)
	// SearchRefresh asks the palette to search again for a query, for one extension's background data. It must not
	// block. Nil makes the request a no-op.
	SearchRefresh func(extensionID, query string)
	// Rename writes an extension's new names and reloads it. It must not block on the extension's own call. Nil answers
	// unavailable.
	Rename func(extensionID string, change api.ExtensionRename) error
}

// documents are the extension's files: one store folder holds all of them.
type documents struct {
	store    *store.Store
	storage  *store.Collection[storageDoc]
	secrets  *store.Collection[secretIndexDoc]
	settings *store.Collection[settingValuesDoc]
	data     *store.Collection[dataCacheDoc]
	drafts   *store.Collection[draftsDoc]
}

// Handler answers the service calls of one extension. It is safe for concurrent use.
type Handler struct {
	pictureReferences pictureReferences
	closed            atomic.Bool
	deps              Deps
	manifest          api.Manifest
	capabilities      map[api.Capability]bool
	logger            *logx.Logger
	fetches           *rateLimiter
	logWrites         *rateLimiter
	actions           *rateLimiter
	notifications     *rateLimiter
	processes         *rateLimiter
	indicatorUpdates  *rateLimiter
	schedules         *scheduleBook
	ocrReads          *rateLimiter
	screenReads       *rateLimiter
	rootRefreshes     *rateLimiter
	aiCalls           *aiquota.Window
	ai                *aiState
	reviews           *uninstallReviews
	openOnce          sync.Once
	openErr           error
	closeOnce         sync.Once
	docs              *documents
	secretsMu         sync.Mutex
	settingsMu        sync.Mutex
	// hostSettings keeps the settings of a built-in in the host's store. Nil means the extension's settings file.
	hostSettings SettingsHost
	// installation is the revision of the extension's files these services answer for; grants bind it.
	installation string
	mcpCalls     *rateLimiter
}

// New returns the services of one extension. Nothing is opened until the extension makes its first call.
func New(deps Deps, manifest api.Manifest) *Handler {
	logs := deps.Logs
	if logs == nil {
		logs = logx.Default()
	}
	return &Handler{
		deps:             deps,
		manifest:         manifest,
		capabilities:     grants.Granted(manifest.Capabilities),
		logger:           logs.With(logx.F{"source": "extension", "extension": manifest.ID}),
		fetches:          newRateLimiter(deps.Clock, fetchesPerMinute),
		logWrites:        newRateLimiter(deps.Clock, logWritesPerMinute),
		actions:          newRateLimiter(deps.Clock, desktopActionsPerMinute),
		notifications:    newRateLimiter(deps.Clock, notificationsPerMinute),
		processes:        newRateLimiter(deps.Clock, processRunsPerMinute),
		indicatorUpdates: newRateLimiter(deps.Clock, indicatorUpdatesPerMinute),
		ocrReads:         newRateLimiter(deps.Clock, ocrReadsPerMinute),
		screenReads:      newRateLimiter(deps.Clock, screenReadsPerMinute),
		rootRefreshes:    newBurstRateLimiter(deps.Clock, rootRefreshBurst, rootRefreshesPerMinute),
		mcpCalls:         newRateLimiter(deps.Clock, mcpCallsPerMinute),
		aiCalls:          aiCallWindow(deps, quotaOwner(manifest)),
		ai:               newAIState(),
		schedules:        newScheduleBook(deps.Clock, scheduledFire(deps, manifest.ID)),
		reviews:          newUninstallReviews(),
	}
}

// Close flushes and closes the extension's store. A handler closed before its first call never opens the store,
// and every later call answers unavailable. Close is safe to call more than once.
func (h *Handler) Close() error {
	h.closed.Store(true)
	h.ai.close()
	h.schedules.close()
	h.openOnce.Do(func() { h.openErr = errHandlerClosed })
	var closeErr error
	h.closeOnce.Do(func() {
		if h.docs != nil {
			closeErr = h.docs.store.Close()
		}
	})
	return closeErr
}

// Serve answers one call. It never panics on a bad argument: every failure is a Failure in the reply.
func (h *Handler) Serve(ctx context.Context, call protocol.ServiceCall) protocol.ServiceReply {
	marker := &waitMark{}
	reply := h.serveMarked(context.WithValue(ctx, waitMarkKey{}, marker), call)
	reply.WaitedForUser = marker.waited
	return reply
}

func (h *Handler) dispatch(ctx context.Context, call protocol.ServiceCall) (any, error) {
	switch call.Service {
	case protocol.ServiceStorage:
		return h.serveStorage(call)
	case protocol.ServiceSecrets:
		return h.serveSecrets(call)
	case protocol.ServiceSettings:
		return h.serveSettings(call)
	case protocol.ServiceLogs:
		return h.serveLogs(call)
	case protocol.ServiceText:
		return h.serveText(call)
	case protocol.ServiceBundle:
		return h.serveBundle(call)
	case protocol.ServiceNetwork:
		return h.serveNetwork(ctx, call)
	case protocol.ServiceDrafts:
		return h.serveDrafts(call)
	case protocol.ServiceNotes:
		return h.serveNotes(ctx, call)
	case protocol.ServiceDesktopClipboard:
		return h.serveDesktopClipboard(call)
	case protocol.ServiceDesktopMenus:
		return h.serveDesktopMenus(ctx, call)
	case protocol.ServiceDesktopApps:
		return h.serveDesktopApps(ctx, call)
	case protocol.ServiceDesktopFiles:
		return h.serveDesktopFiles(ctx, call)
	case protocol.ServiceDesktopShell:
		return h.serveDesktopShell(ctx, call)
	case protocol.ServiceDesktopWindows:
		return h.serveDesktopWindows(ctx, call)
	case protocol.ServiceDesktopSelection:
		return h.serveDesktopSelection(ctx, call)
	case protocol.ServiceDesktopKeyboard:
		return h.serveDesktopKeyboard(ctx, call)
	case protocol.ServiceDesktopPaste:
		return h.servePaste(ctx, call)
	case protocol.ServiceClipboardHistory:
		return h.serveClipboardHistory(ctx, call)
	case protocol.ServiceOCR:
		return h.serveOCR(ctx, call)
	case protocol.ServiceSystem:
		return h.serveSystem(ctx, call)
	case protocol.ServiceShortcuts:
		return h.serveShortcuts(ctx, call)
	case protocol.ServiceAccount:
		return h.serveAccount(call)
	case protocol.ServiceUpdates:
		return h.serveUpdates(call)
	case protocol.ServiceDiagnostics:
		return h.serveDiagnostics(call)
	case protocol.ServiceJobs:
		return h.serveJobs(call)
	case protocol.ServiceExtensions:
		return h.serveExtensions(ctx, call)
	case protocol.ServicePreferences:
		return h.servePreferences(ctx, call)
	case protocol.ServiceTools:
		return h.serveTools(ctx, call)
	case protocol.ServiceViews:
		return h.serveViews(call)
	case protocol.ServiceIndicators:
		return h.serveIndicators(call)
	case protocol.ServiceScheduler:
		return h.serveScheduler(call)
	case protocol.ServiceSchedules:
		return h.serveSchedules(call)
	case protocol.ServiceAI:
		return h.serveAI(ctx, call)
	case protocol.ServiceBuilder:
		return h.serveBuilder(call)
	case protocol.ServiceLearnings:
		return h.serveLearnings(call)
	case protocol.ServiceToolServers:
		return h.serveToolServers(ctx, call)
	case protocol.ServiceMCPTools:
		return h.serveMCPTools(ctx, call)
	case protocol.ServiceExtension:
		return h.serveExtension(call)
	case protocol.ServiceDictation:
		return h.serveDictation(ctx, call)
	case protocol.ServiceCameras:
		return h.serveCameras(call)
	case protocol.ServicePalette:
		return nil, errPaletteIsHostOnly
	}
	return nil, invalid("unknown service %q", call.Service)
}

// openedDocuments opens the extension's store on first use and returns its typed documents.
func (h *Handler) openedDocuments() (*documents, error) {
	h.openOnce.Do(func() { h.docs, h.openErr = h.openDocuments() })
	return h.docs, h.openErr
}

func (h *Handler) openDocuments() (*documents, error) {
	if h.deps.Files == nil || h.deps.DataRoot == "" {
		return nil, unavailable("extension storage is not available in this build")
	}
	dir := filepath.Join(h.deps.DataRoot, h.manifest.ID)
	st, err := store.Open(h.deps.Files, h.deps.Clock, dir)
	if err != nil {
		return nil, unavailable("cannot open the extension's data folder: %v", err)
	}
	return &documents{
		store:    st,
		storage:  store.Doc(st, storageFile, 1, newStorageDoc),
		secrets:  store.Doc(st, secretsFile, 1, newSecretIndex),
		settings: store.Doc(st, settingsFile, 1, newSettingValues),
		data:     store.Doc(st, dataCacheFile, 1, newDataCache),
		drafts:   store.Doc(st, draftsFile, 1, newDraftsDoc),
	}, nil
}

// decodeArgs reads the JSON arguments of one operation. Missing arguments decode as the zero value.
func decodeArgs(raw json.RawMessage, into any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return invalid("the arguments do not fit the operation")
	}
	return nil
}

// scheduledFire hands a due run to the host, which runs it through the extension's manager.
func scheduledFire(deps Deps, extID string) func(api.Invocation) {
	return func(inv api.Invocation) {
		if deps.RunScheduled != nil {
			deps.RunScheduled(extID, inv)
		}
	}
}
