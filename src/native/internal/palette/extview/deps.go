package extview

import (
	"context"
	"encoding/json"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Deps are the services a view uses. Each asynchronous one calls its done function on the UI thread through OnUI; the
// host owns the timeouts and the processes. A nil Clock or Cache disables snapshots, and a nil OnUI runs callbacks in
// place (tests).
type Deps struct {
	// ChatExited notifies the host when a built-in AI chat page leaves or hides.
	ChatExited              func(id string)
	CommandSnapshots        *CommandSnapshots
	CommandSnapshotIdentity func(extID string) any
	// ExtensionIcon is the icon an extension names in its manifest, which its rows that name no icon draw. Nil means
	// none.
	ExtensionIcon func(extID string) string
	InvokeRefresh func(ctx context.Context, extID string, in api.Invocation, done func(api.Result, *api.Failure))
	// Invoke runs a request nobody chose by hand, such as a follow-up action, an autosave or a selection change. The
	// host treats it as background: an effect that asks the user is refused.
	Invoke func(extID string, in api.Invocation, done func(api.Result, *api.Failure))
	// InvokeUserAction runs an action the user chose in a view or a form they submitted. Nil falls back to Invoke.
	InvokeUserAction func(extID string, in api.Invocation, done func(api.Result, *api.Failure))
	// InvokeCommand is used only by a root command's primary action. Views and secondary actions use Invoke.
	InvokeCommand        func(extID string, in api.Invocation, done func(api.Result, *api.Failure))
	InvokeCommandContext func(ctx context.Context, extID string, in api.Invocation, done func(api.Result, *api.Failure))
	// InvokeViewAction is used for user-initiated run actions in a view.
	InvokeViewAction func(extID string, in api.Invocation, done func(api.Result, *api.Failure))
	// Answer runs a handler on the calling goroutine, under ctx, and returns its result. Search rows use it, since their
	// provider runs off the UI thread and needs the answer to build its rows. Nil leaves those rows empty.
	Answer        func(ctx context.Context, extID string, in api.Invocation) (api.Result, *api.Failure)
	Load          func(extID, loader string, done func([]api.Item, *api.SnapshotEvidence, *api.Failure))
	LoadImage     func(ctx context.Context, ref string, done func(*ui.Bitmap))
	LoadGridImage func(context.Context, GridImageRequest, func(GridImageResult))
	OpenURL       func(url string)
	// CopyText writes text to the clipboard and reports a failure as a toast on h. Paste sends a paste or typing action to
	// the app in front, through the services of extension extID, and hides the palette first. Nil makes those actions
	// report unavailable.
	CopyText func(h search.Host, text string)
	// CopyImage copies a file for the originating installation, or reports failure as a toast.
	CopyImage func(h search.Host, extID, path string, identity any)
	// LinkCard returns the preview of a web address for a detail pane's link card: its status, and the title,
	// description, site and picture the host read. It starts the read when there is none yet and never blocks. Nil draws
	// no card.
	LinkCard func(url string) api.LinkCard
	Paste    func(h search.Host, extID string, action api.Action)
	// RecordPaletteShortcut pushes the recorder of the palette shortcut onto h. Nil makes the action report unavailable.
	RecordPaletteShortcut func(h search.Host)
	// ReadSetting returns the stored value of a declared setting of extension extID, and WriteSetting saves one (both
	// through the extension's settings service). RecordSetting pushes the host's recorder for a setting that holds an
	// accelerator, and RowAccessory gives the host's edge text for a settings row, when it has one. Nil makes the
	// settings rows report unavailable, or show their own text.
	ReadSetting  func(extID, key string) (json.RawMessage, error)
	WriteSetting func(extID, key string, value json.RawMessage) error
	// SettingValueCheck returns the check that refuses a value the setting's declaration cannot, such as a microphone
	// that is not connected, or nil when the setting has none. A check may ask the OS, so a settings row runs it off the
	// UI thread before WriteSetting. Nil accepts every value.
	SettingValueCheck func(extID, key string) func(json.RawMessage) error
	// ToggleSetting runs the originating installation's checked setting service asynchronously.
	ToggleSetting func(extID, key string, identity any, done func(error))
	RecordSetting func(h search.Host, extID, key string)
	RowAccessory  func(extID, rowID string) (accessory, subtitle string, ok bool)
	// ReadDisplay returns the display text another built-in publishes for the shared setting a row shows, for the
	// settings view of reader readerID. Nil makes such a row show its own accessory.
	ReadDisplay func(readerID string, ref api.SettingRef) (string, bool)
	// HostOperation runs a host operation of a built-in's ActionHost action on h. Nil makes it report unavailable.
	HostOperation func(h search.Host, extID, op string)
	// SignIn runs the host's sign-in flow for the palette's account, on h. Nil makes the account action report unavailable.
	SignIn func(h search.Host)
	// RevealTitle is the title of the Command-Enter action a row with a file gets, such as "Show in Finder". Empty
	// makes it "Reveal in File Manager".
	RevealTitle string
	// OpenPath opens a file or folder with its default app, and RevealPath selects it in the file manager. Nil makes
	// the action report unavailable.
	OpenPath   func(path string)
	RevealPath func(path string)
	// ActionSupported reads cheap host support snapshots. Nil preserves legacy discovery.
	ActionSupported func(action api.Action) bool
	// OperationsSupported checks explicit row requirements. Nil preserves unknown/legacy presentation.
	OperationsSupported func(required []api.Operation) bool
	// PreviewFile runs the installation-bound preview operation asynchronously.
	PreviewFile func(extID, path string, identity any, done func(error))
	// OpenWith opens a file with the app at appPath, and Trash
	// moves a file to the Trash. Nil makes the action report unavailable; failures show as a toast.
	OpenWith func(path, appPath string) error
	Trash    func(path string) error
	// Indicate shows a result's toast as a passive indicator owned by the extension. Nil shows the message under the
	// search field instead.
	Indicate func(extID string, input api.IndicatorInput)
	// RunSystem runs an OS command by its op, off the UI thread. done receives the sentence to show when the OS did not
	// run it, and "" when it did. Nil makes system ops report unavailable.
	RunSystem func(op string, done func(failure string))
	// SystemCommand dispatches an OS operation for the originating installation.
	SystemCommand func(extID, op, pane string, identity any, done func(failure string))
	// ShellAction runs a confirmed descriptor for its originating installation.
	ShellAction func(context.Context, string, api.ShellCommand, any, func(api.ShellResult, error))
	// ShortcutAction performs a shortcut operation of extension extID on the action target names: record pushes the
	// recorder onto h, and remove drops the user's shortcut. Nil makes the action report unavailable.
	ShortcutAction func(h search.Host, extID, op, target string)
	// ToolServerCredential asks the user for a credential of an MCP server in a host-owned, masked prompt, and
	// ToolServerConfig takes typed, pasted or edited server config in a host-owned editor. Neither value reaches
	// extension extID, which is always a built-in: the session refuses both actions from any other extension. Nil
	// leaves the action unavailable.
	ToolServerCredential func(h search.Host, extID string, credential api.ToolServerCredential)
	ToolServerConfig     func(h search.Host, extID string, action api.Action)
	// MCPToolAccess asks the user, in a host-owned question, to let the installation of extension extID that identity
	// names call one tool of an MCP server. Nil leaves the action unavailable.
	MCPToolAccess func(h search.Host, extID string, identity any, tool api.MCPToolRef)
	// RunUpdate performs an update operation of the app's updater (check, download, install or channel) and returns the
	// reason it refused, if it did. Target is the channel a channel operation chooses, or empty for the next channel.
	// Nil makes update actions report unavailable.
	RunUpdate func(op, target string) error
	Files     platform.FS
	Clock     platform.Clock
	Cache     Cache
	OnUI      func(fn func())
	// HyperKey is the Hyper key that shortcut labels show as ✦. It is asked on each label. Nil shows none.
	HyperKey func() string
	// Dialog shows the native file and folder choosers for path fields. Nil makes those fields report unavailable.
	Dialog platform.FileDialog
	// Drafts keeps the unsaved text of editors. Nil keeps editors without autosave.
	Drafts DraftStore
	// Window performs a window action of extension extID: a companion window it opens, shows, hides, toggles or closes.
	// The palette hides before the call. Nil makes the action report unavailable.
	Window func(extID string, action api.Action, identity any)
	// Pages opens the web page of a webview or camera view. Nil, or a system without a web view, makes those views
	// say the system cannot show them.
	Pages platform.WebPages
	// Permissions reads the OS camera permission before a camera view starts, and asks for camera and microphone
	// access for a webview that declares them. Nil skips both.
	Permissions platform.Permissions
	// Cameras remembers the camera each camera view chose. Nil keeps the choice for the life of the session.
	Cameras CameraMemory
	// CameraList is the host's camera list, which keys camera views by stable camera IDs and fills their Cameras menu.
	// It is read off the UI thread. Nil, or a system that cannot list cameras, falls back to the cameras the page lists.
	CameraList platform.Cameras
	// IsDark reports the palette's appearance, which a web page's theme follows. Nil means light.
	IsDark func() bool
	// Reply draws a chat reply's Markdown, following src, streaming until done reports true. Nil draws the text plain.
	Reply func(src func() string, done func() bool)
	// PickFiles opens the chooser for what a chat message attaches, any file, and hands what was read to done on the UI
	// thread: pictures as pictures when pictures is set, every other file by its path. Nil hides the attach control of
	// chat views.
	PickFiles func(pictures bool, done func(chat.Attachments))
	// PasteImages reads the picture on the clipboard into a chat image for a paste into a chat composer, with the copy of
	// the problem when it could not be read. Nil leaves those pastes to their text.
	PasteImages func() ([]chat.Image, string)
	// Chats runs the chat actions: the chat store takes the new chats, sends, stops, tier changes and removals. Nil makes
	// those actions report unavailable.
	Chats ChatPages
	// KeyboardAllow offers the built-in chat's Allow on its own shortcut. It is false where the system cannot tell a key
	// pressed anew from a held key's repeat, so a held shortcut never answers a later question; Allow is then a click.
	KeyboardAllow bool
	// Review returns the review page of the extension a builder chat wrote, or nil when it is no longer installed.
	Review func(extension string) *palette.View
}

// ChatPages is the chat store as the chat actions use it. Start creates a chat of kind (conversation or builder), bound to
// extension when it is not empty, and sends prompt first when it is not empty; it returns the chat's ID. The built-in shows
// the chat, so the store never builds a page. Send with an empty text and nothing attached sends nothing. Refuse refuses the
// waiting call callID. Only the host allows a call: PendingApproval and Approve serve the Allow of the built-in chat page,
// bound to the question token its transcript row shows, and no extension action reaches them.
type ChatPages interface {
	// Start creates a chat; typedByUser is true only when prompt is the text the human typed into the composer.
	Start(kind, prompt, extension string, typedByUser bool) (chatID string, err error)
	// Send sends a message. typedByUser is true only for the text the human typed into the built-in chat composer.
	Send(chatID, text string, attached chat.Attachments, typedByUser bool) error
	// Regenerate and Retry take byUser: true only when the user chose them in the built-in chat page, whose turn is the
	// user's; anything an extension or a follow-up asks for is background.
	Regenerate(chatID string, byUser bool) error
	Refuse(chatID, callID string) error
	PendingApproval(chatID string) (chat.Approval, bool)
	// Answering reports whether a turn of the chat still runs, also where its transcript shows nothing running yet.
	Answering(chatID string) bool
	Approve(approval chat.Approval) error
	Stop(chatID string)
	SetTier(chatID string, tier chat.Tier) error
	Remove(chatID string) error
	// Retry leaves the chat alone and starts a new one from the request the answer at index replied to. shown is the
	// transcript the user chose from; the store refuses it when the chat has changed since. It returns the new chat's ID,
	// which is not empty when the chat exists even though its first reply could not start, and the error says why.
	Retry(chatID string, index int, shown []api.ChatMessage, byUser bool) (newChatID string, err error)
}

// ContextChats is the part of the chat pages that starts a chat about what the user looks at. StartAbout captures what
// about asks for and calls done on the UI thread with the new chat, the notes on what could not be attached, or the
// reason nothing was captured. Only a built-in extension's action reaches it.
type ContextChats interface {
	StartAbout(prompt string, about api.ChatContext, typedByUser bool, done func(chatID string, notes []string, err error))
}

// userActionInvoker is the runner of an action the user chose: InvokeUserAction, or Invoke without one.
func (d Deps) userActionInvoker() func(extID string, in api.Invocation, done func(api.Result, *api.Failure)) {
	if d.InvokeUserAction != nil {
		return d.InvokeUserAction
	}
	return d.Invoke
}
