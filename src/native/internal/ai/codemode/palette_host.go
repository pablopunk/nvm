package codemode

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// PaletteTarget is what a palette ref binds: the item's stable identity, the identity of the operation selecting it
// runs, and, for an extension's command, the installation revision of that extension. An open runs only while all three
// are what the search found.
type PaletteTarget struct {
	Identity  string
	Operation string
	Revision  string
}

// PaletteHit is one item a palette search found: its public metadata, which the model reads, and the target its ref binds,
// which stays with the host.
type PaletteHit struct {
	Item   api.PaletteItem
	Target PaletteTarget
}

// PaletteOpening is an open the host prepared and the user is asked about: the item, what selecting it does, and the
// host's binding to the palette page the question shows on.
type PaletteOpening struct {
	Item   api.PaletteItem
	Target PaletteTarget
	// NavigationOnly is set for an item the host lists as only showing a page; every other item is External.
	NavigationOnly bool
	// Effect is the consequence selecting the item has, in the user's words after its title, such as "cancels the
	// running timer", when the host knows it.
	Effect string
	// RunsExtensionCode is set for a command whose own code runs, which a private turn refuses.
	RunsExtensionCode bool
	// Presentation is the host's opaque binding to the palette showing and page that were current at the question.
	Presentation any
}

// PaletteHost is the host's palette catalog, which only the gate of the built-in AI's programs reaches; extensions have
// no palette service. Search lists public metadata from the declared catalog and runs no extension code. Prepare finds
// a target again, refuses one whose operation or revision changed, and binds the palette page showing now. Open runs
// the prepared item's primary action as a user's selection does, on that page only, after checking the target again.
type PaletteHost interface {
	Search(ctx context.Context, query string) []PaletteHit
	Prepare(ctx context.Context, target PaletteTarget) (PaletteOpening, error)
	Open(ctx context.Context, opening PaletteOpening, prompt string) error
}
