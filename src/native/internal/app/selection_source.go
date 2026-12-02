package app

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// selectionNameTimeout bounds the naming of the summon's window for the question about a read.
const selectionNameTimeout = 500 * time.Millisecond

// selectionReadable reports whether the built-in AI may read the selection of the app a summon opened over: only
// where the copy gesture runs with the guarded checks, the approved app and window checked natively before the read
// and the copy, a positive check that the focused field is not a password field, and a clipboard change counter.
// Today that is macOS alone; X11 has no check of the focused field. Fix with AI keeps its own gate.
func (p *App) selectionReadable() bool {
	return p.ports.SelectedText != nil && p.ports.Clipboard != nil &&
		p.ports.Capabilities.Supported(platform.CapabilitySelectionCopy) &&
		p.ports.Capabilities.Supported(platform.CapabilitySelectionGuardedRead) &&
		selection.SupportsGuardedRead(p.ports.SelectedText, p.ports.Clipboard)
}

// summons is the app each summon opened over, read through the shared selection engine, made on first use.
func (p *App) summons() *selection.Summons {
	p.selectionSummonsOnce.Do(func() {
		p.selectionSummons = selection.NewSummons(p.extensionSelection(), selectionHandoff{p: p}, p.nameSelectionSummon)
	})
	return p.selectionSummons
}

// beginSelectionSummon records front, the app in front as the palette opens, and the window the palette captured. It
// reads nothing. A palette shown again over itself keeps the summon it has.
func (p *App) beginSelectionSummon(front platform.WindowApp) {
	if !p.selectionReadable() || (p.Palette != nil && p.Presented()) {
		return
	}
	source := p.summonedSource()
	if front.PID <= 0 {
		front.PID = source.PID
	}
	p.summons().Begin(front, source)
}

// nameSelectionSummon names the app and the focused window of summon for the question, where the window system can.
func (p *App) nameSelectionSummon(ctx context.Context, summon selection.Summon) selection.Summon {
	if p.ports.Windows == nil || summon.App.PID <= 0 {
		return summon
	}
	ctx, cancel := context.WithTimeout(ctx, selectionNameTimeout)
	defer cancel()
	window, err := p.ports.Windows.FocusedWindow(ctx, summon.App.PID)
	if err != nil {
		return summon
	}
	if summon.App.Name == "" {
		summon.App.Name = window.AppName
	}
	summon.Window, summon.WindowTitle = window.Key, window.Title
	return summon
}

// frontAppAtSummon is the app the palette's summon capture found in front, or none.
func (p *App) frontAppAtSummon() platform.WindowApp {
	record := p.windowFocus.load()
	if !record.known {
		return platform.WindowApp{}
	}
	return platform.WindowApp{PID: record.target.PID, BundleID: record.target.BundleID, Name: record.appName}
}

// endSelectionSummon ends the summon as the palette starts to hide: questions asked in it read nothing from now on.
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

// beginSummon records what the AI may read later of the app the palette opens over: its selection and its window.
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
