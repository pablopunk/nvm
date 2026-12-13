package protocol

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// WriteTextArgs puts text on the clipboard. Concealed asks clipboard history to skip it.
type WriteTextArgs struct {
	Text      string `json:"text"`
	Concealed bool   `json:"concealed,omitempty"`
}

// SelectionTextResult is the selection of the source window: its text, and Found false when nothing was selected.
type SelectionTextResult struct {
	Text  string `json:"text"`
	Found bool   `json:"found"`
}

// ReplaceTextArgs is the text that replaces the selection of the source window.
type ReplaceTextArgs struct {
	Text string `json:"text"`
}

// PathArgs names a file or folder on this computer.
type PathArgs struct {
	Path string `json:"path"`
}

// URLArgs names a web link.
type URLArgs struct {
	URL string `json:"url"`
}

// QueryArgs carries a search string.
type QueryArgs struct {
	Query string `json:"query"`
}

// NotifyArgs is one operating-system notification: a title and a body, both plain text.
type NotifyArgs struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// Action is what a click runs; the host replaces it with an identifier it keeps.
	Action *api.NotificationAction `json:"action,omitempty"`
}

// CapabilityArgs names a public capability, as api.System.HasCapability does.
type CapabilityArgs struct {
	Name string `json:"name"`
}

// PermissionArgs names a permission kind, as api.System.RequestPermission and OpenPermissionPane do.
type PermissionArgs struct {
	Kind string `json:"kind"`
}

// IconResult is an app icon as a data URL, or Found false when the system has none.
type IconResult struct {
	DataURL string `json:"dataUrl,omitempty"`
	Found   bool   `json:"found"`
}

// FocusArgs names one window handle from a listing.
type FocusArgs struct {
	Handle api.WindowHandle `json:"handle"`
}

// ApplyArgs lays out the focused window of the app the invocation targets.
type ApplyArgs struct {
	Layout  api.WindowLayout            `json:"layout"`
	Options api.WindowManagementOptions `json:"options"`
}

// FocusNeighborArgs names a direction and whether the search wraps around.
type FocusNeighborArgs struct {
	Direction string `json:"direction"`
	Wrap      bool   `json:"wrap"`
}

// SwitchDesktopArgs names the desktop to move to: next or previous.
type SwitchDesktopArgs struct {
	Direction string `json:"direction"`
}

// ApplyToArgs places one listed window.
type ApplyToArgs struct {
	Handle  api.WindowHandle            `json:"handle"`
	Layout  api.WindowLayout            `json:"layout"`
	Options api.WindowManagementOptions `json:"options"`
}

// ClipboardGetResult is one history entry, or Found false when it is gone.
type ClipboardGetResult struct {
	Found bool               `json:"found"`
	Entry api.ClipboardEntry `json:"entry"`
}

// IDsArgs names history entries.
type IDsArgs struct {
	IDs []string `json:"ids"`
}

// ClearArgs filters a history clear. Empty Types and zero OlderThanMs clear every entry.
type ClearArgs struct {
	Types       []string `json:"types,omitempty"`
	OlderThanMs int64    `json:"olderThanMs,omitempty"`
}

// OCRImageArgs names an image file to read.
type OCRImageArgs struct {
	Input   api.OCRInput   `json:"input"`
	Options api.OCROptions `json:"options"`
}

// OCRScreenArgs reads the whole screen.
type OCRScreenArgs struct {
	Options api.OCROptions `json:"options"`
}

// OCRRegionArgs reads one rectangle of the screen, in physical screen coordinates.
type OCRRegionArgs struct {
	Region  api.Rect       `json:"region"`
	Options api.OCROptions `json:"options"`
}

// ShellExecArgs runs one program with its arguments.
type ShellExecArgs struct {
	Command string           `json:"command"`
	Args    []string         `json:"args,omitempty"`
	Options api.ShellOptions `json:"options"`
}

// ShellScriptArgs runs one script: shell source for Script, AppleScript source for AppleScript.
type ShellScriptArgs struct {
	Script  string           `json:"script"`
	Options api.ShellOptions `json:"options"`
}

// ShellWhichArgs names a program to look up on the user's PATH.
type ShellWhichArgs struct {
	Command string `json:"command"`
}

// WriteImageArgs puts a PNG on the clipboard as a data URL. Concealed asks clipboard history to skip it.
type WriteImageArgs struct {
	DataURL   string `json:"dataUrl"`
	Concealed bool   `json:"concealed,omitempty"`
}

// ImageResult is a clipboard image as a PNG data URL, or Found false when the clipboard holds no image.
type ImageResult struct {
	DataURL string `json:"dataUrl,omitempty"`
	Found   bool   `json:"found"`
}

// FindArgs names the folders of one walk and its options.
type FindArgs struct {
	Roots   []string        `json:"roots"`
	Options api.FindOptions `json:"options"`
}

// ThumbnailResult is a picture of a file as a PNG data URL, or Found false when the file has no picture.
type ThumbnailResult struct {
	URL   string `json:"url,omitempty"`
	Found bool   `json:"found"`
}

// WriteBytesArgs names a file to write and its content. Overwrite replaces an existing file.
type WriteBytesArgs struct {
	Path      string `json:"path"`
	Data      []byte `json:"data"`
	Overwrite bool   `json:"overwrite,omitempty"`
}

// TypeTextArgs types text into the frontmost app. Options carries the delay between characters.
type TypeTextArgs struct {
	Text    string          `json:"text"`
	Options api.TypeOptions `json:"options"`
}

// PathsArgs names several files or folders on this computer, such as the apps a running-state call asks about.
type PathsArgs struct {
	Paths []string `json:"paths"`
}

// PrefixArgs names the action IDs a shortcut read covers: those that start with Prefix.
type PrefixArgs struct {
	Prefix string `json:"prefix"`
}

// ShortcutArgs names the action whose global shortcut a set or remove changes. Accelerator is the canonical form a set
// binds; a remove leaves it empty. Expect, when set, is the table revision the change was prepared on: the host refuses
// the change when the table moved since.
type ShortcutArgs struct {
	ActionID    string `json:"actionId"`
	Accelerator string `json:"accelerator,omitempty"`
	Expect      string `json:"expect,omitempty"`
}

// ShortcutChange is a shortcut change the host prepared before anyone approves it: the command, the canonical
// accelerator (empty for a removal) with its label, the shortcut it replaces, the commands whose default shortcut it
// takes, and the revision of the table it was prepared on. Host-only; extensions never read it.
type ShortcutChange struct {
	ActionID    string
	Title       string
	Accelerator string
	Label       string
	Current     string
	Displaced   []string
	Revision    string
}

// AliasArgs names an alias and, for an add, the action it finds in the root search.
type AliasArgs struct {
	ActionID string `json:"actionId,omitempty"`
	Alias    string `json:"alias"`
}

// AliasChange is an alias change the host prepared before anyone approves it: the alias as it will be saved, and the
// action that gains it, or for a removal the action that has it now, with its title. Host-only; extensions never read
// it.
type AliasChange struct {
	ActionID string
	Title    string
	Alias    string
}

// UninstallTrashArgs names a reviewed uninstall by its token and the items of it to move to the Trash.
type UninstallTrashArgs struct {
	Token string   `json:"token"`
	IDs   []string `json:"ids"`
}

// WriteFileTextArgs names a text file to write and its content. Overwrite replaces an existing file. Expect, when set,
// names the file the write may replace: the write is refused when another stands at the path.
type WriteFileTextArgs struct {
	Path      string                 `json:"path"`
	Text      string                 `json:"text"`
	Overwrite bool                   `json:"overwrite,omitempty"`
	Expect    *platform.FileIdentity `json:"expect,omitempty"`
}

// MoveFileArgs moves or renames a file or folder to a path that is free. Expect, when set, names the item the move may
// take: the move is refused when another stands at From.
type MoveFileArgs struct {
	From   string                 `json:"from"`
	To     string                 `json:"to"`
	Expect *platform.FileIdentity `json:"expect,omitempty"`
}

// TrashFileArgs moves a file or folder to the Trash. Expect, when set, names the item it may take.
type TrashFileArgs struct {
	Path   string                 `json:"path"`
	Expect *platform.FileIdentity `json:"expect,omitempty"`
}

// IndexArgs carries the options of an index read or rebuild.
type IndexArgs struct {
	Options api.IndexOptions `json:"options"`
}

// SearchIndexArgs names the text to match in the file index and the options that filter the match.
type SearchIndexArgs struct {
	Query   string           `json:"query"`
	Options api.IndexOptions `json:"options"`
}

// OpenWithArgs names a file and the application to open it with, by its bundle path.
type OpenWithArgs struct {
	Path    string `json:"path"`
	AppPath string `json:"appPath"`
}

// WriteHTMLArgs puts HTML and its plain-text flavor on the clipboard.
type WriteHTMLArgs struct {
	HTML      string `json:"html"`
	Text      string `json:"text"`
	Concealed bool   `json:"concealed,omitempty"`
}

// WriteFilesArgs puts a list of file paths on the clipboard, as a file manager copy does.
type WriteFilesArgs struct {
	Paths     []string `json:"paths"`
	Concealed bool     `json:"concealed,omitempty"`
}

// WriteImageFileArgs puts the PNG file at Path on the clipboard.
type WriteImageFileArgs struct {
	Path      string `json:"path"`
	Concealed bool   `json:"concealed,omitempty"`
}

// ImageFileResult is a clipboard image written to a file the host owns, or Found false when there is no image.
type ImageFileResult struct {
	File  api.FileRef `json:"file"`
	Found bool        `json:"found"`
}

// FormatsArgs names the formats a Read takes, in order. Empty means every format.
type FormatsArgs struct {
	Formats []string `json:"formats,omitempty"`
}

// ContentArgs carries one ClipboardContent to write.
type ContentArgs struct {
	Content api.ClipboardContent `json:"content"`
}
