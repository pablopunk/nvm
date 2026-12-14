package app

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/palette/widgetstrip"
	"github.com/pablopunk/nvm/native/internal/search"
)

// widgetHost is the root's widget strip, made on first use over the stored layout. The extensions service reaches it
// off the UI thread, so it is made once.
func (p *App) widgetHost() *widgetstrip.Host {
	p.widgetsOnce.Do(func() {
		layout := p.widgetLayout
		if layout == nil {
			layout = widgetstrip.OpenLayout(nil)
		}
		p.widgets = widgetstrip.New(widgetstrip.Deps{
			Source: p.widgetSource, Layout: layout, OnUI: p.onUI, Redraw: p.redrawWidgets, Action: p.widgetAction,
			LoadImage: p.loadWidgetImage, Tweak: p.tweakWidgetExtension, Clock: p.ports.Clock,
			ExtensionActions: p.widgetExtensionActions,
		})
	})
	return p.widgets
}

func (p *App) widgetSource() widgetstrip.Source {
	if m := p.extensionManager(); m != nil {
		return m
	}
	return nil
}

// redrawWidgets follows the strip's new cards: the palette moves the keyboard off a card that went away, then draws.
func (p *App) redrawWidgets() {
	if p.Palette != nil {
		p.WidgetsChanged()
	}
}

// widgetAction maps a card's action to one the palette runs as it runs a root row's action.
func (p *App) widgetAction(extID string, action api.Action) search.Action {
	m := p.extensionManager()
	if m == nil {
		return search.Action{Title: action.Title, Disabled: "Extensions are still loading"}
	}
	return extview.ActionFor(p.extensionViewDeps(m), extID, action)
}

// tweakWidgetExtension opens the extension's own builder chat, as its Tweak with AI does, with draft in the composer for
// the user to send.
func (p *App) tweakWidgetExtension(extID, draft string) search.Action {
	return search.Action{Title: "Tweak with AI", Dismiss: search.DismissNever, Payload: draft, Run: func(h search.Host) {
		h.Push(p.startedChatViewWithDraft("builder", "", extID, draft, false))
	}}
}

func (p *App) loadWidgetImage(ctx context.Context, ref string) *ui.Bitmap {
	return loadExtensionBitmapContext(ctx, p.ports.FS, ref, p.ports.PublicHTTP)
}

// widgetExtensionActions are what an installed extension's row adds to its menu, such as Tweak with AI, for its cards'
// menus. Built-in extensions have no source to tweak, as their rows have none.
func (p *App) widgetExtensionActions(extID string) []search.Action {
	m := p.extensionManager()
	if m == nil || m.IsBuiltIn(extID) {
		return nil
	}
	return p.builtInRowActions(extID, "", m.Title(extID))
}
