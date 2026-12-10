package app

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/palette/widgetstrip"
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
			Source: p.widgetSource, Layout: layout, OnUI: p.onUI, Redraw: p.redrawWidgets, Run: p.runWidgetAction,
			LoadImage: p.loadWidgetImage,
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

func (p *App) redrawWidgets() {
	if p.Palette != nil {
		p.Redraw()
	}
}

// runWidgetAction runs a card's action as a root row's action runs.
func (p *App) runWidgetAction(extID string, action api.Action) {
	m := p.extensionManager()
	if m == nil || p.Palette == nil {
		return
	}
	p.RunAction(extview.ActionFor(p.extensionViewDeps(m), extID, action))
}

func (p *App) loadWidgetImage(ctx context.Context, ref string) *ui.Bitmap {
	return loadExtensionBitmapContext(ctx, p.ports.FS, ref, p.ports.PublicHTTP)
}
