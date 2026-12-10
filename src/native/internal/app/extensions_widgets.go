package app

import (
	"slices"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette/widgetstrip"
	"github.com/pablopunk/nvm/native/internal/search"
)

// withWidgets marks the records of the extensions that draw widgets with whether they show and their place.
func (e extensionsEditor) withWidgets(records []api.ExtensionRecord) []api.ExtensionRecord {
	host := e.widgetHost()
	if host == nil {
		return records
	}
	for place, id := range host.Extensions() {
		i := slices.IndexFunc(records, func(r api.ExtensionRecord) bool { return r.ID == id })
		if i < 0 {
			continue
		}
		records[i].HasWidgets, records[i].WidgetsShown, records[i].WidgetPlace = true, host.Layout().Shown(id), place+1
	}
	return records
}

// SetWidgets shows or hides the cards of an extension that draws widgets, as its row's Show or Hide Widgets does.
func (e extensionsEditor) SetWidgets(id string, shown bool) error {
	host := e.widgetHost()
	if host == nil || !slices.Contains(host.Extensions(), id) {
		return extensionRefusal("no running extension with widgets has the id %q", id)
	}
	host.Layout().SetShown(id, shown)
	e.onUI(host.LayoutChanged)
	return nil
}

// OrderWidgets puts the named extensions' widgets first, in that order.
func (e extensionsEditor) OrderWidgets(ids []string) error {
	host := e.widgetHost()
	if host == nil {
		return extensionRefusal("no extension draws widgets")
	}
	all := host.Extensions()
	for i, id := range ids {
		if !slices.Contains(all, id) {
			return extensionRefusal("no running extension with widgets has the id %q", id)
		}
		if slices.Contains(ids[:i], id) {
			return extensionRefusal("%q is named twice", id)
		}
	}
	host.Layout().PutFirst(ids)
	e.onUI(host.LayoutChanged)
	return nil
}

func (e extensionsEditor) widgetHost() *widgetstrip.Host {
	if e.widgets == nil {
		return nil
	}
	return e.widgets()
}

// widgetActions are the row actions that show or hide extension id's widgets and move them along the strip.
func (p *App) widgetActions(id string) []search.Action {
	host := p.widgetHost()
	all := host.Extensions()
	place := slices.Index(all, id)
	if place < 0 {
		return nil
	}
	layout := host.Layout()
	toggle := search.Action{Title: "Hide Widgets", Dismiss: search.DismissNever, Run: func(h search.Host) {
		layout.SetShown(id, false)
		host.LayoutChanged()
		h.Refresh()
	}}
	if !layout.Shown(id) {
		toggle = search.Action{Title: "Show Widgets", Dismiss: search.DismissNever, Run: func(h search.Host) {
			layout.SetShown(id, true)
			host.LayoutChanged()
			h.Refresh()
		}}
	}
	actions := []search.Action{toggle}
	if place > 0 {
		actions = append(actions, p.moveWidgetsAction("Move Widgets Left", id, -1))
	}
	if place < len(all)-1 {
		actions = append(actions, p.moveWidgetsAction("Move Widgets Right", id, 1))
	}
	return actions
}

func (p *App) moveWidgetsAction(title, id string, delta int) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) {
		host := p.widgetHost()
		if host.Layout().Move(id, host.Extensions(), delta) {
			host.LayoutChanged()
			h.Refresh()
		}
	}}
}
