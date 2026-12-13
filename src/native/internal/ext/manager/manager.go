// Package manager is the host's one view of the extensions on disk: it scans the extensions folder, keeps one
// supervised runtime per runnable extension, hot-reloads a folder whose content changed, and answers the
// palette's questions (search, run, list, source). Installs and removals go through package install, so a
// failed write never leaves a visible half-extension behind.
//
// Layer: ext. The package imports api, bundle, enablement, install, protocol, supervisor, platform and the
// standard library.
package manager

import (
	"github.com/pablopunk/nvm/native/internal/ext/bundled"
	systemfeat "github.com/pablopunk/nvm/native/internal/features/system"
	"path/filepath"
	"sort"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ai/extai"
	"github.com/pablopunk/nvm/native/internal/ai/quota"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/bundle"
	"github.com/pablopunk/nvm/native/internal/ext/enablement"
	"github.com/pablopunk/nvm/native/internal/ext/install"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/ext/sourcecheck"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/features/notes"
	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Ports are the OS and time services the manager uses. The composition root supplies the real set; tests can
// substitute fakes. Keychain, Network (the public-address port), Clipboard and Logs feed the context services;
// nil ones make the services that need them unavailable.
type Ports struct {
	Files platform.FS
	// FilePictures and PrepareFilePicture are the file pictures the services offer.
	FilePictures       platform.FilePictures
	PrepareFilePicture func(path string)
	FileIndex          services.FileIndex
	Clock              platform.Clock
	Worker             platform.Worker
	Processes          platform.Processes
	Keychain           platform.Keychain
	Network            platform.HTTP
	Clipboard          platform.Clipboard
	Logs               *logx.Logger
	// The desktop services. Each one is optional: a nil port answers unavailable for the services that need it.
	Shell          platform.Shell
	Commands       platform.Commands
	Capabilities   platform.Capabilities
	OS             string
	Windows        services.WindowEngine
	Desktops       platform.DesktopSwitcher
	SystemCommands *systemfeat.Services
	// Frontmost names the app in front for the apps service. Nil answers unavailable.
	Frontmost services.FrontmostSource
	Menus     services.MenuPort
	// Notifier shows the notifications of the system service. Nil answers unavailable.
	Notifier platform.Notifier
	// NoticeActions keeps what a click on an extension's notification runs. Nil refuses notifications with an action.
	NoticeActions services.NoticeActions
	// Permissions reads and acts on the OS permissions of the system service. Nil lists none.
	Permissions services.PermissionSurface
	// Updates reads the state of the app's updater for the updates service. Nil answers unavailable.
	Updates services.UpdateSurface
	// Diagnostics reads the support records and files problem reports. Nil keeps none.
	Diagnostics services.DiagnosticsSurface
	// Jobs lists the background jobs and changes them for the jobs service. Nil lists none.
	Jobs services.JobsSurface
	// Schedules keeps the recurring runs extensions register. Nil answers unavailable.
	Schedules  services.SchedulesSurface
	Extensions services.ExtensionsEditor
	Shortcuts  services.ShortcutTable
	// Preferences reads and changes every extension's declared settings for extensions that declare preferences.
	Preferences services.PreferenceEditor
	// Tools lists and runs the extensions' AI tools for extensions that declare tools.
	Tools services.AIToolHost
	// ShortcutEditor and AliasEditor change the user's shortcuts and aliases for extensions that declare shortcuts.write.
	ShortcutEditor services.ShortcutEditor
	AliasEditor    services.AliasEditor
	Account        services.AccountState
	Chats          services.ChatReader
	Builder        services.BuilderPort
	Learnings      services.LearningsPort
	ToolServers    *services.ToolServersPort
	// HostOwnedPaths are the files and folders no extension file operation may change (services.Deps.HostOwnedPaths).
	HostOwnedPaths []string
	OCR            *ocr.Service
	History        func() *clipboard.History
	// ClipboardImages makes the files and thumbnails of clipboard pictures for the desktop.clipboard and history services.
	ClipboardImages services.ClipboardImages
	Confirm         services.ConfirmFunc
	Notes           func() *notes.Store
	// SettingsPanes lists the operating system's settings panes for the system service.
	SettingsPanes func() []api.SettingsPane
	// Places lists the standard folders of the home folder for the system service.
	Places func() []api.Place
	// Indicators draws the passive indicators of extensions.
	Indicators services.IndicatorSurface
	// Dictation records speech for extensions. Nil makes ctx.dictation unavailable.
	Dictation services.DictationEngine
	// Cameras lists the cameras for extensions. Nil makes ctx.cameras unavailable.
	Cameras platform.Cameras
	// AI makes the model calls of extensions. Nil makes ctx.AI unavailable.
	AI *extai.Service
	// Selection reads, replaces and undoes the selected text of extensions. Nil makes ctx.desktop.selection unavailable.
	Selection services.SelectionEngine
	// Apps quits, force quits, hides and reports the running state of the indexed apps. Nil makes them unavailable.
	Apps services.AppLifecycle
	// Paste sends the paste and typing actions of extensions to the app in front. Nil makes them unavailable.
	Paste services.PasteEngine
	// Notify shows a failure of an extension's action to the user, such as a refused AppleScript. Nil logs only.
	Notify services.NotifyFunc
}

// Options tune the child processes of every extension.
type Options struct {
	// Executable is this binary, which serves the child role.
	Executable    string
	MemoryLimit   uint64
	ResidentLimit uint64
	Budgets       map[string]supervisor.Budget
	// DataRoot holds one data folder per extension, named after its id.
	DataRoot string
	// Home is the user's home folder, which "~" in shell arguments stands for.
	Home string
	// OnChange runs after any extension's runtime changes state, so a view showing it can redraw. It runs on its
	// own goroutine and must not block.
	OnChange func()
	// CommandsChange runs when a durable command snapshot changes, without implying a runtime lifecycle change.
	CommandsChange func()
	// MenuBarRefresh receives an extension's RefreshMenuBar calls. It must not block.
	MenuBarRefresh func(extensionID string)
	// RootRefresh receives an extension's InvalidateRoot calls. It must not block.
	RootRefresh func(extensionID string)
	// ViewsInvalidate receives an extension's Views.Invalidate calls. It must not block.
	ViewsInvalidate func(extensionID string)
	// AIQuota shares each extension's model-call count with the app's other callers of the same owner.
	AIQuota *quota.Registry
	// SearchRefresh receives an extension's RefreshSearch calls. It must not block.
	SearchRefresh func(extensionID, query string)
	// Rename receives an extension's Self().Rename calls. It must not block on the extension's own call.
	Rename func(extensionID string, change api.ExtensionRename) error
	// BuiltIns are the extensions compiled into the app. They run in the host and are always on.
	BuiltIns []api.Extension
	// BuiltInSettings returns the host's store for a built-in's settings, such as config.json, or nil when the built-in
	// keeps its settings in its own file.
	BuiltInSettings func(id string) services.SettingsHost
	// LegacyStatePath is the 1.x state file. A folder that names a 1.x source file takes its enabled state from it on
	// its first scan. Empty means no 1.x state is read.
	LegacyStatePath string
	// RunObserver optionally observes extension run lifecycle outcomes.
	RunObserver RunObserver
}

// Manager owns the extensions folder root. It is safe for concurrent use.
type Manager struct {
	ports       Ports
	root        string
	enabled     *enablement.Set
	config      supervisor.Config
	serviceDeps services.Deps
	// builtInSettings is Options.BuiltInSettings.
	builtInSettings func(id string) services.SettingsHost
	mu              sync.Mutex
	editGeneration  uint64
	editPrevious    map[string]editPrior
	loadGeneration  uint64
	closed          bool // set by Close under mu; nothing is remembered or written afterwards
	entries         map[string]*entry
	// commands keeps each extension's durable commands once they are known; see CachedCommands.
	commands       commandCache
	snapshots      *commandSnapshots
	commandsChange func()
	runObserver    RunObserver
	// legacyStatePath is the 1.x state file read by inheritLocked.
	legacyStatePath string
}

// entry is one extension folder: the version on disk, the runtime that runs it when it can run, and the host
// services that runtime calls.
type entry struct {
	snapshotIdentity *byte
	bundle           bundle.Bundle
	runtime          runner
	host             *services.Handler
	// builtin marks an entry compiled into the app: it has no folder, no review and no enabled state.
	builtin bool
	// platforms are the OSes the source's OS-specific calls exist on, read from the source alone (see package
	// sourcecheck). The nil set is every OS.
	platforms api.Platforms
	// enabledApplied is the enabled state this entry's runtime was started or left stopped for.
	enabledApplied bool
	// generation names this load of the extension; see api.AIToolRecord.Generation.
	generation uint64
	// drawsWidgets says the source declares Widgets, read from the text, so a source that no longer loads still asks
	// the strip for a card that says it needs updating.
	drawsWidgets bool
}

// New opens the extensions folder root, removes leftovers of interrupted installs, and loads every extension.
// Enabled extensions start in the background; nothing here waits for them.
func New(ports Ports, root string, enabled *enablement.Set, opts Options) (*Manager, error) {
	if err := install.Sweep(ports.Files, root); err != nil {
		return nil, err
	}
	m := &Manager{
		ports:           ports,
		root:            root,
		enabled:         enabled,
		builtInSettings: opts.BuiltInSettings,
		commandsChange:  opts.CommandsChange,
		snapshots:       openCommandSnapshots(ports.Files, opts.DataRoot),
		runObserver:     opts.RunObserver,
		config: supervisor.Config{
			Worker:        ports.Worker,
			Clock:         ports.Clock,
			Processes:     ports.Processes,
			Executable:    opts.Executable,
			MemoryLimit:   opts.MemoryLimit,
			ResidentLimit: opts.ResidentLimit,
			Budgets:       opts.Budgets,
			OnStateChange: opts.OnChange,
			Log:           ports.Logs,
		},
		serviceDeps: services.Deps{
			Files:              ports.Files,
			FilePictures:       ports.FilePictures,
			PrepareFilePicture: ports.PrepareFilePicture,
			FileIndex:          ports.FileIndex,
			Clock:              ports.Clock,
			DataRoot:           opts.DataRoot,
			Keychain:           ports.Keychain,
			Network:            ports.Network,
			Clipboard:          ports.Clipboard,
			Logs:               ports.Logs,
			MenuBarRefresh:     opts.MenuBarRefresh,
			RootRefresh:        opts.RootRefresh,
			AIQuota:            opts.AIQuota,
			SearchRefresh:      opts.SearchRefresh,
			Rename:             opts.Rename,
			Bundles:            bundled.Shipped(),
			Notes:              ports.Notes,
			Displays:           services.NewSharedDisplays(),

			Shell:           ports.Shell,
			ViewsInvalidate: opts.ViewsInvalidate,
			Commands:        ports.Commands,
			Home:            opts.Home,
			Capabilities:    ports.Capabilities,
			OS:              ports.OS,
			Windows:         ports.Windows,
			Desktops:        ports.Desktops,
			SystemCommands:  ports.SystemCommands,
			Frontmost:       ports.Frontmost,
			Menus:           ports.Menus,
			Notifier:        ports.Notifier,
			NoticeActions:   ports.NoticeActions,
			Permissions:     ports.Permissions,
			Updates:         ports.Updates,
			Diagnostics:     ports.Diagnostics,
			Jobs:            ports.Jobs,
			Schedules:       ports.Schedules,
			Extensions:      ports.Extensions,
			Preferences:     ports.Preferences,
			Tools:           ports.Tools,
			Shortcuts:       ports.Shortcuts,
			ShortcutEditor:  ports.ShortcutEditor,
			AliasEditor:     ports.AliasEditor,
			Account:         ports.Account,
			OCR:             ports.OCR,
			Indicators:      ports.Indicators,
			Dictation:       ports.Dictation,
			Cameras:         ports.Cameras,
			AI:              ports.AI,
			Chats:           ports.Chats,
			Builder:         ports.Builder,
			Learnings:       ports.Learnings,
			ToolServers:     ports.ToolServers,
			HostOwnedPaths:  ports.HostOwnedPaths,
			Selection:       ports.Selection,
			Paste:           ports.Paste,
			Apps:            ports.Apps,
			History:         ports.History,
			ClipboardImages: ports.ClipboardImages,
			Confirm:         ports.Confirm,
			Notify:          ports.Notify,

			SettingsPanes: ports.SettingsPanes,
			Places:        ports.Places,
		},
		entries:         map[string]*entry{},
		legacyStatePath: opts.LegacyStatePath,
	}
	m.serviceDeps.RunScheduled = m.runScheduled
	m.serviceDeps.CommandDeclared = m.commandDeclared
	m.config.OnSourceChanged = m.rescanAfterSourceChange
	m.registerBuiltIns(opts.BuiltIns)
	if err := m.Refresh(); err != nil {
		return nil, err
	}
	return m, nil
}

// Refresh rescans the folder. A new folder is loaded, a changed one is replaced (its old runtime stops and the
// new one starts when enabled), and a removed one is stopped and forgotten.
func (m *Manager) Refresh() error {
	bundles, err := bundle.Scan(m.ports.Files, m.root)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshLocked(bundles)
	return nil
}

func (m *Manager) refreshLocked(bundles []bundle.Bundle) {
	m.editGeneration++
	m.inheritLocked(bundles)
	seen := map[string]bool{}
	for _, loaded := range bundles {
		key := filepath.Base(loaded.Dir)
		seen[key] = true
		if current, ok := m.entries[key]; ok && current.bundle.Hash == loaded.Hash {
			continue
		}
		m.replaceLocked(key, loaded)
	}
	for key, current := range m.entries {
		if !seen[key] && !current.builtin {
			stopEntry(current)
			m.commands.forget(current.bundle.Manifest.ID)
			delete(m.entries, key)
		}
	}
}

// replaceLocked swaps the entry for key with one holding loaded. The old runtime is stopped first, so two
// versions never run at once.
func (m *Manager) replaceLocked(key string, loaded bundle.Bundle) {
	if old, ok := m.entries[key]; ok {
		stopEntry(old)
		m.commands.forget(old.bundle.Manifest.ID)
	}
	m.commands.forget(loaded.Manifest.ID)
	next := &entry{bundle: loaded, platforms: sourcecheck.SupportedPlatforms(loaded.Sources), generation: m.nextLoadGenerationLocked(),
		drawsWidgets: loaded.Declares(protocol.EntryPoints[protocol.MethodWidgets])}
	if loaded.Runnable() {
		next.host = services.NewForInstallation(m.serviceDeps, loaded.Manifest, loaded.Hash)
		next.runtime = supervisor.NewForRevision(m.config, loaded.Manifest.Identity, filepath.Join(loaded.Dir, bundle.SourceFile), loaded.Hash, next.host)
		if m.isEnabled(loaded.Manifest) {
			next.enabledApplied = true
			if m.supportedHere(next) {
				m.startEntry(next)
			}
		}
	}
	m.entries[key] = next
}

func (m *Manager) nextLoadGenerationLocked() uint64 {
	m.loadGeneration++
	return m.loadGeneration
}

// stopEntry stops the entry's child and then closes its services, which flushes the extension's data.
func stopEntry(e *entry) {
	if e.runtime != nil {
		e.runtime.Stop()
	}
	if e.host != nil {
		_ = e.host.Close()
	}
}

// sortedKeysLocked returns the entry keys in order, for stable listings.
func (m *Manager) sortedKeysLocked() []string {
	keys := make([]string, 0, len(m.entries))
	for key := range m.entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// Close stops every runtime. The manager must not be used afterwards.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	m.editGeneration++
	for _, e := range m.entries {
		m.commands.forget(e.bundle.Manifest.ID)
		stopEntry(e)
	}
}
