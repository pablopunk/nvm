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

// beginSelectionSummon holds the text field of front, the app in front as the palette opens. A palette shown again
// over itself keeps the summon it has.
func (p *App) beginSelectionSummon(front platform.WindowApp) {
	if !p.selectionReadable() || (p.Palette != nil && p.Presented()) {
		return
	}
	p.summons().Begin(front)
}

// frontAppAtSummon is the app the palette's summon capture found in front, or none. The selection hold refuses any
// other app, so focus moving before the hold starts never moves what it reads.
func (p *App) frontAppAtSummon() platform.WindowApp {
	record := p.windowFocus.load()
	if !record.known {
		return platform.WindowApp{}
	}
	return platform.WindowApp{PID: record.target.PID, BundleID: record.target.BundleID}
}

// endSelectionSummon ends the summon as the palette starts to hide, before its window goes: questions asked in it
// read nothing from now on, and its field is let go without waiting for the OS.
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
	return codemode.Offers{SelectionRead: p.selectionReadable(), ScreenRead: p.screenReadable()}
}

// beginSummon records what the AI may read later of the app the palette opens over: its text field and its window.
func (p *App) beginSummon() {
	front := p.frontAppAtSummon()
	p.beginSelectionSummon(front)
	p.beginScreenSummon(front)
}

// endSummon ends both records as the palette starts to hide or the app quits.
func (p *App) endSummon() {
	p.endSelectionSummon()
	p.endScreenSummon()
}
