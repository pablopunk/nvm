package child

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// remotePalette searches and opens the palette's commands and views through the host. A failed search reads as none.
type remotePalette struct {
	link *hostLink
}

func (p remotePalette) Search(query string) []api.PaletteItem {
	var items []api.PaletteItem
	_ = p.link.Call(protocol.ServicePalette, protocol.OpSearch, protocol.QueryArgs{Query: query}, &items)
	return items
}

// Open asks the host to select the item a search returned, as the user would, and returns the reason it refused.
func (p remotePalette) Open(ref string) error {
	return p.link.Call(protocol.ServicePalette, protocol.OpOpen, protocol.PaletteOpenArgs{Ref: ref}, nil)
}

// OpenWithPrompt asks the host to open the builder's new extension entry with prompt in its composer.
func (p remotePalette) OpenWithPrompt(ref, prompt string) error {
	return p.link.Call(protocol.ServicePalette, protocol.OpOpenWithPrompt, protocol.PaletteOpenArgs{Ref: ref, Prompt: prompt}, nil)
}
