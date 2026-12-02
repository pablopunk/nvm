package app

import (
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// selectionReadable reports whether this computer can read the selection of the text field a summon held.
func (p *App) selectionReadable() bool {
	return p.ports.SelectionSources != nil && p.ports.Capabilities.Supported(platform.CapabilitySelectionTargetedRead)
}

// summons is the text field each summon held, made on first use.
func (p *App) summons() *selection.Summons {
	p.selectionSummonsOnce.Do(func() {
		p.selectionSummons = selection.NewSummons(p.ports.SelectionSources)
	})
	return p.selectionSummons
}

// beginSelectionSummon holds the text field the palette opens over. A palette shown again over itself keeps the
// summon it has.
func (p *App) beginSelectionSummon() {
	if !p.selectionReadable() || (p.Palette != nil && p.Presented()) {
		return
	}
	p.summons().Begin()
}

// endSelectionSummon lets the summon's text field go; questions asked in it read nothing from now on.
func (p *App) endSelectionSummon() {
	if p.selectionReadable() {
		p.summons().End()
	}
}

// aiSelection is the selected text the built-in AI may read, or nil where this computer cannot read it.
func (p *App) aiSelection() tools.Selection {
	if !p.selectionReadable() {
		return nil
	}
	return p.summons()
}

// conversationOffers names the conversation tools outside programs this computer offers.
func (p *App) conversationOffers() codemode.Offers {
	return codemode.Offers{SelectionRead: p.selectionReadable()}
}
