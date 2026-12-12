package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Storage is per-extension JSON state in app data. It is for first-paint snapshots and small
// settings-like state. Credentials belong in Secrets, and unsaved text in Drafts.
//
// Methods cannot take type parameters in Go, so typed reads go through Memo[T] and the
// into-pointer convention: Get decodes into the value pointed to by into.
type Storage interface {
	Get(key string, into any) (found bool, err error)
	Set(key string, value any) error
	Delete(key string) error
	Clear() error
	// Memo runs load at most once per ttl and stores the JSON result under key.
	Memo(key string, ttl time.Duration, into any, load func() (any, error)) error
	// MemoStale returns stale data while a background refresh runs, up to staleTTL.
	MemoStale(key string, ttl, staleTTL time.Duration, into any, load func() (any, error)) error
}

// Memo is the typed form of Storage.Memo.
func Memo[T any](storage Storage, key string, ttl time.Duration, load func() (T, error)) (T, error) {
	var out T
	err := storage.Memo(key, ttl, &out, func() (any, error) { return load() })
	return out, err
}

// Secrets is per-extension credential storage, encrypted by the OS keychain. Values never enter
// logs, analytics or Storage. Operations fail rather than write plaintext on an unverified system.
type Secrets interface {
	Get(name string) (value string, found bool, err error)
	Set(name, value string) error
	Delete(name string) error
	Clear() error
}

// Cache is process-memory only and scoped to the extension. It is lost on restart.
type Cache interface {
	Get(key string) (value any, found bool)
	Stale(key string) (value any, found bool)
	Set(key string, value any, ttl time.Duration)
	Has(key string) bool
	// Invalidate drops one key, or everything when key is empty.
	Invalidate(key string)
}

// SettingDefinition describes one user-visible setting that the extension exposes. Value is the default. The host
// refuses every write that CheckValue refuses: Choices (type string) lists the only values a setting takes, and Min and
// Max (type number, or no type for a number that may be null) bound a number. A choice row draws Choices.
type SettingDefinition struct {
	ID          string          `json:"id"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	Type        string          `json:"type,omitempty"`
	Value       json.RawMessage `json:"value,omitempty"`
	Choices     []SettingChoice `json:"choices,omitempty"`
	Min         *float64        `json:"min,omitempty"`
	Max         *float64        `json:"max,omitempty"`
}

// Settings reads and writes the settings the manifest declares. Writes need the settings.write capability, which
// the host enforces, and an undeclared id is not found.
type Settings interface {
	Definitions() []SettingDefinition
	Get(id string, into any) error
	// Set resolves after the value is saved and fails with the reason when it cannot be saved.
	Set(id string, value any) error
	Toggle(id string) (value json.RawMessage, err error)
	// PublishDisplay sets the text another built-in's settings row shows for setting id, which the manifest lists in
	// Publishes. Built-ins only.
	PublishDisplay(id string, text string) error
}

// LogLevel orders log records.
type LogLevel string

const (
	LogDebug LogLevel = "debug"
	LogInfo  LogLevel = "info"
	LogWarn  LogLevel = "warn"
	LogError LogLevel = "error"
)

// LogEntry is one record returned by Logs.Recent. Data is the JSON the extension logged.
type LogEntry struct {
	TimestampMs int64           `json:"timestampMs"`
	Level       LogLevel        `json:"level"`
	Source      string          `json:"source"`
	Scope       string          `json:"scope,omitempty"`
	ExtensionID string          `json:"extensionId,omitempty"`
	CommandID   string          `json:"commandId,omitempty"`
	Message     string          `json:"message"`
	Data        json.RawMessage `json:"data,omitempty"`
}

// LogQuery filters Logs.Recent. Zero fields are unset.
type LogQuery struct {
	Limit       int      `json:"limit,omitempty"`
	Level       LogLevel `json:"level,omitempty"`
	Source      string   `json:"source,omitempty"`
	SinceMs     int64    `json:"sinceMs,omitempty"`
	Query       string   `json:"query,omitempty"`
	ExtensionID string   `json:"extensionId,omitempty"`
}

// Logs writes file-backed diagnostic records. Never log secrets, clipboard text or file contents;
// the host redacts known shapes but cannot know everything.
type Logs interface {
	Log(level LogLevel, message string, data any)
	Recent(query LogQuery) ([]LogEntry, error)
}

// TemplateOptions tunes Text.Template. Built-in variables include date, time, datetime, uuid,
// selectedText, clipboard and cursor. Explicit Variables override them.
type TemplateOptions struct {
	Variables map[string]string `json:"variables,omitempty"`
	// IncludeClipboard and IncludeSelectedText default to true when permitted.
	IncludeClipboard    *bool `json:"includeClipboard,omitempty"`
	IncludeSelectedText *bool `json:"includeSelectedText,omitempty"`
	// PromptMissing reports unknown variables in TemplateResult.Missing for ctx.Input().Prompt.
	PromptMissing bool   `json:"promptMissing,omitempty"`
	CursorToken   string `json:"cursorToken,omitempty"`
}

// TemplateResult is the expanded text, plus the cursor's UTF-8 byte offset into Text when the template had {cursor}.
type TemplateResult struct {
	Text    string   `json:"text"`
	Cursor  *int     `json:"cursor,omitempty"`
	Missing []string `json:"missing,omitempty"`
}

// Text expands snippet and quicklink templates with the host's standard variables.
type Text interface {
	Template(input string, options TemplateOptions) (TemplateResult, error)
}

// Data declares lazily loaded view sources. The returned DataSource is assigned to View.Source;
// the host owns the loading lifecycle and calls DataLoader.LoadItems with the loader id.
type Data interface {
	Loader(loader string, retry bool) DataSource
	StaleWhileRevalidate(loader, cacheKey string, ttl, staleTTL time.Duration, retry bool) DataSource
	// Bundled names a dataset the app ships. Its records are decoded once and kept.
	Bundled(name string) Bundle
}

// Bundle is a read-only dataset the app ships.
type Bundle interface {
	// Records returns the dataset's records in the order the app ships them.
	Records() ([]BundleRecord, error)
}

// BundleRecord is one row of a bundled dataset.
type BundleRecord struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Subtitle string            `json:"subtitle,omitempty"`
	Keywords []string          `json:"keywords,omitempty"`
	Fields   map[string]string `json:"fields,omitempty"`
}

// Drafts resolves unsaved editor text. A draft is recovery state, not the record itself.
type Drafts interface {
	// Commit marks the draft persisted at a new version after the extension wrote its record.
	Commit(key, version string) (bool, error)
	// Discard drops a draft, e.g. after deleting the record it belongs to.
	Discard(key string) error
}

// ClipboardQuery filters clipboard history reads.
type ClipboardQuery struct {
	Text  string   `json:"text,omitempty"`
	Limit int      `json:"limit,omitempty"`
	Types []string `json:"types,omitempty"`
}

// ClipboardEntry is one clipboard history record. ImagePath is valid only while the entry stays in
// history; the host deletes unreferenced images, so extensions must not keep it.
type ClipboardEntry struct {
	ID           string `json:"id"`
	Type         string `json:"type,omitempty"`
	Text         string `json:"text,omitempty"`
	ImageDataURL string `json:"imageDataUrl,omitempty"`
	ImagePath    string `json:"imagePath,omitempty"`
	VideoURL     string `json:"videoUrl,omitempty"`
	FilePath     string `json:"filePath,omitempty"`
	// FilePaths is every file of a file-list copy. FilePath is the first of them, as 1.x names it.
	FilePaths []string `json:"filePaths,omitempty"`
	// HTML is the markup of an HTML copy; Text is its plain-text flavor.
	HTML         string `json:"html,omitempty"`
	ThumbnailURL string `json:"thumbnailUrl,omitempty"`
	CreatedAtMs  int64  `json:"createdAtMs,omitempty"`
}

// ClipboardHistory reads and removes Nevermind's clipboard history. Removals return counts.
type ClipboardHistory interface {
	List(query ClipboardQuery) ([]ClipboardEntry, error)
	Get(id string) (entry ClipboardEntry, found bool, err error)
	// Copy puts an entry back on the clipboard with its formats; found is false once it left history. It writes the
	// system clipboard, so the extension declares desktop.clipboard next to clipboard.history, and it runs only from
	// RunAction, never while rows render in RootItems, SearchItems or LoadItems.
	Copy(id string) (found bool, err error)
	Remove(ids []string) (removed int, err error)
	// Clear removes entries matching the optional types and age filter.
	Clear(types []string, olderThanMs int64) (removed int, err error)
}

// ShortcutRecord is one active global shortcut.
type ShortcutRecord struct {
	ActionID string `json:"actionId"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	// Accelerator is the canonical stored form, such as Command+Alt+K. Match or store it; never show it.
	Accelerator string `json:"accelerator"`
	// Label is the accelerator as the user reads it on this platform, such as ⌘⌥K, with their Hyper key shown as ✦K.
	// Show this; empty when none is bound.
	Label  string `json:"label,omitempty"`
	Scope  string `json:"scope"`
	Source string `json:"source"` // user or extension
}

// Shortcuts reads the shortcut table and changes the user's global shortcuts and aliases; changes need shortcuts.write.
type Shortcuts interface {
	List() []ShortcutRecord
	// Palette returns the app-wide shortcut that opens Nevermind.
	Palette() ShortcutRecord
	// Aliases returns the user's aliases for the action IDs that start with prefix.
	Aliases(prefix string) map[string][]string
	// AddAlias makes the phrase alias find actionID at the root; an alias has one action.
	AddAlias(actionID, alias string) error
	RemoveAlias(alias string) error
	// Bindable lists every command that can take a shortcut, bound or not.
	Bindable() []ShortcutRecord
	// Set binds a canonical accelerator to actionID, or fails with the reason.
	Set(actionID, accelerator string) (ShortcutRecord, error)
	Remove(actionID string) error
}

// Account reports whether the palette is signed in. Credentials never reach an extension.
type Account interface {
	SignedIn() bool
}

// IndicatorStatus is the visual state of a passive indicator.
type IndicatorStatus string

const (
	IndicatorRecording    IndicatorStatus = "recording"
	IndicatorTranscribing IndicatorStatus = "transcribing"
	IndicatorLoading      IndicatorStatus = "loading"
	IndicatorSuccess      IndicatorStatus = "success"
	IndicatorError        IndicatorStatus = "error"
)

// IndicatorInput describes a passive, always-on-top status indicator that never takes focus.
// DurationMs hides it after that long; zero keeps it until Hide.
type IndicatorInput struct {
	ID         string          `json:"id,omitempty"`
	Title      string          `json:"title"`
	Subtitle   string          `json:"subtitle,omitempty"`
	Status     IndicatorStatus `json:"status,omitempty"`
	Value      int             `json:"value,omitempty"`
	Total      int             `json:"total,omitempty"`
	DurationMs int64           `json:"durationMs,omitempty"`
	// Compact keeps the indicator at the same pill size across updates. Long text is shortened to fit.
	Compact bool `json:"compact,omitempty"`
}

// Indicators shows status while a command runs in the background, for example during dictation. An empty ID names
// the extension's default indicator, and the host keeps each extension's indicators apart from every other's.
type Indicators interface {
	Show(input IndicatorInput) error
	Update(input IndicatorInput) error
	Hide(id string) error
}

// SystemLabels are intent-named, OS-appropriate titles.
type SystemLabels struct {
	RevealInFileManager string `json:"revealInFileManager"`
	PreviewFile         string `json:"previewFile"`
	OpenSystemSettings  string `json:"openSystemSettings"`
	KeyboardSettings    string `json:"keyboardSettings"`
	// SettingsCommand is the OS's name for the command that opens its settings app.
	SettingsCommand string `json:"settingsCommand"`
}

// System is host metadata and a few system actions. Use HasCapability to omit unsupported rows from discovery
// instead of duplicating platform checks. Names are dotted: "windows.always-on-top", "ocr",
// "keyboard.type-text", "quick-look", "window-management", "windows.switch-desktop".
// The window-management family does not promise desktop switching; check the operation separately.
// It asks about OS features, never the manifest: a declared capability such as network is always granted.
// Probes do not request permissions, and support does not imply current permission.
// Notify, RequestPermission and OpenPermissionPane act: Notify needs the notify declaration, and the permission
// prompt and pane need system.
type System interface {
	OS() string
	HasCapability(name string) bool
	Labels() SystemLabels
	// SettingsPanes lists the System Settings panes the OS has, in the order it shows them. Empty where the OS has none.
	SettingsPanes() []SettingsPane
	// Places lists the standard folders of the user's home, in the order the palette shows them. Empty without a home.
	Places() []Place
	// Notify shows an operating-system notification with a title and a body. It needs the notify declaration. It has no
	// click action; use NotifyWith for one. It returns an error when the user or the OS turned notifications off, and
	// when the system cannot show them.
	Notify(title, body string) error
	// NotifyWith shows a notification that, when the user clicks it, runs one of this extension's own commands with the
	// arguments given, which opens the palette there. It needs the notify declaration, as Notify does.
	NotifyWith(notification Notification) error
	// Permissions lists the OS permissions the platform has, with the state the OS reports for each.
	Permissions() []PermissionStatus
	// RequestPermission asks the OS to show its prompt for a permission kind. It fails with the reason when the OS has
	// no prompt for it, and the extension then opens the pane instead.
	RequestPermission(kind string) error
	// OpenPermissionPane opens the System Settings pane that reviews a permission kind.
	OpenPermissionPane(kind string) error
}

// SettingsPane is one pane of the operating system's settings app. Setting an ActionSystem op of
// "open-system-settings" to ID opens it.
type SettingsPane struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Place is a standard folder of the user's home, such as Downloads. Path is absolute; an ActionOpenPath action opens it.
type Place struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Clock is the only source of the current time for extension code. Hosts inject it so that tests
// can advance time instead of sleeping, the same rule the host follows for its own packages.
type Clock interface {
	Now() time.Time
}

// Windows builds window actions for independent companion windows. Each returns an Action; the
// host performs it. Overloads from the TypeScript API collapse into WindowRef and WindowOptions.
type Windows interface {
	Create(view View, options WindowOptions) Action
	Show(ref WindowRef) Action
	Hide(ref WindowRef) Action
	Toggle(ref WindowRef) Action
	Close(ref WindowRef) Action
}

// DataSourceFrom is a convenience for the most common DataSource: a loader without a cache.
func DataSourceFrom(loader string) DataSource {
	return DataSource{Loader: loader}
}

// Operations of an ActionShortcut action. Record opens the recorder for the action's shortcut, remove drops the
// shortcut the user chose for it, and copy-command copies the command line that runs the action from a terminal or a
// compositor binding ("<program> run <action-id>").
const (
	ShortcutOpRecord      = "record"
	ShortcutOpRemove      = "remove"
	ShortcutOpCopyCommand = "copy-command"
)

// Notification is an operating-system notification. Action says what a click on it does; without one the click only
// dismisses it.
type Notification struct {
	Title  string              `json:"title"`
	Body   string              `json:"body,omitempty"`
	Action *NotificationAction `json:"action,omitempty"`
}

// NotificationAction is what a click on a notification does: it runs one command of the extension that posted it, as
// `nvm run` does, with Arguments as its launch arguments. The command must declare those arguments (see
// CommandArgument), and a command that shows a view opens the palette on it. The host keeps the action and gives the
// notification only an opaque identifier, so the action is never part of what the system shows or stores, and a click
// can run nothing but a command of the extension that posted it.
type NotificationAction struct {
	Command   string            `json:"command"`
	Arguments map[string]string `json:"arguments,omitempty"`
}

// Validate checks that the action names a command and that its arguments are within the command argument bounds.
func (a NotificationAction) Validate() error {
	if a.Command == "" {
		return errors.New("a notification action needs a command")
	}
	if len(a.Arguments) > MaxCommandArguments {
		return fmt.Errorf("a notification action passes at most %d arguments", MaxCommandArguments)
	}
	for name, value := range a.Arguments {
		if name == "" || len(name) > MaxCommandArgumentNameBytes || len(value) > MaxCommandArgumentValueBytes {
			return errors.New("a notification action argument is empty or too long")
		}
	}
	return nil
}
