package api

// PaletteItemKind is the stable kind of a palette item.
type PaletteItemKind string

const (
	// PaletteCommand is one of Nevermind's own commands, such as Settings or Check for Updates.
	PaletteCommand PaletteItemKind = "command"
	// PaletteExtensionCommand is a command an extension adds, a built-in's included.
	PaletteExtensionCommand PaletteItemKind = "extension-command"
	// PaletteUpdate is the current update entry, such as Restart to Update.
	PaletteUpdate PaletteItemKind = "update"
	// PaletteNewExtension is the AI builder's new extension entry, which OpenWithPrompt opens with its composer filled in.
	PaletteNewExtension PaletteItemKind = "new-extension"
)

// PaletteItem is the public metadata of one item the user can open from the palette. Ref is an opaque handle that works
// only in the chat turn whose search returned it.
type PaletteItem struct {
	Ref   string          `json:"ref"`
	Title string          `json:"title"`
	Kind  PaletteItemKind `json:"kind"`
	// Extension is the title of the extension that adds the item, empty for Nevermind's own commands.
	Extension string `json:"extension,omitempty"`
	// TakesPrompt marks the item OpenWithPrompt opens with its composer filled in.
	TakesPrompt bool `json:"takesPrompt,omitempty"`
}

// Palette finds and opens what the user can open from the palette. Host-only: only the built-in AI's programs reach it,
// and every open asks the user; an extension's call is refused. Search reads the declared catalog and runs no extension
// code. Open selects the item on the page the user approved, as the user would. OpenWithPrompt fills the builder's
// composer; the user still sends it.
type Palette interface {
	Search(query string) []PaletteItem
	Open(ref string) error
	OpenWithPrompt(ref, prompt string) error
}
