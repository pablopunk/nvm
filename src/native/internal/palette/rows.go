package palette

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/search"
)

// listItem is what a list row shows of a result, compared whole: a row's content is made again only when its item
// changed, so a refresh, a rank change or the cursor moving makes nothing anew.
type listItem struct {
	key                           string
	section, title, subtitle      string
	accessory, icon, iconFallback string
	glyph, tone, iconPath         string
	imageShape, drag, dragImage   string
	image, fileIcon               *ui.Bitmap
	filePicture                   bool
	tintTitle, prominent, busy    bool
	disabled, contextual, enters  bool
	grip, toggle, toggleOn        bool
}

// listItems are the rows of the results as the list shows them. A query fallback is prominent while it is chosen or no
// stronger match is listed, so it follows the cursor.
func (p *Palette) listItems(dark bool) []listItem {
	strong := p.hasStrongSearchMatch()
	keys := p.resultKeys()
	grip := p.rowsReorderable()
	items := make([]listItem, len(p.results))
	for i, it := range p.results {
		items[i] = listItem{
			key: keys[i], title: it.Title, subtitle: it.Subtitle, accessory: it.Accessory, toggle: it.Toggle, toggleOn: it.ToggleOn,
			icon: it.Icon, iconFallback: it.IconFallback, glyph: it.Glyph, tone: it.Tone, iconPath: it.IconPath,
			imageShape: it.ImageShape, drag: strings.Join(it.DragPaths, "\x00"), dragImage: it.DragImage,
			image: imageForAppearance(it, dark), tintTitle: it.TintTitle, busy: it.Busy, disabled: it.Disabled,
			contextual: it.Contextual, enters: hasDefaultAction(it) && !it.Disabled,
			prominent: it.Prominent && (!it.QueryFallback || i == p.chosen || !strong),
			grip:      grip && !it.Disabled,
		}
		if it.Section != "" && (i == 0 || p.results[i-1].Section != it.Section) {
			items[i].section = it.Section
		}
		items[i].fileIcon, items[i].filePicture = p.filePicture(items[i])
	}
	return items
}

// filePicture is the picture the host has now for a row's file: a thumbnail (picture) or the system icon of its kind.
// It is part of the row's item, so a picture that arrives after the row showed makes the row again on the next redraw.
func (p *Palette) filePicture(it listItem) (*ui.Bitmap, bool) {
	if it.image != nil || it.iconPath == "" || p.opts.Icon == nil {
		return nil, false
	}
	return p.opts.Icon(it.iconPath)
}

// listRowKey keeps an identified result mounted when its title or rank changes. Anonymous rows use their position
// with a learning key or title.
func listRowKey(results []search.Item, i int) string {
	item := results[i]
	duplicates := 0
	if item.ID != "" {
		for _, candidate := range results {
			if sameResult(candidate, item) {
				duplicates++
			}
		}
	}
	return rowKey(item, i, duplicates > 1)
}

// listRowKeys are the keys of all the results, as listRowKey gives them, found in one pass.
func listRowKeys(results []search.Item) []string {
	type identity struct{ id, kind, provider, source string }
	identityOf := func(it search.Item) identity { return identity{it.ID, it.Kind, it.Provider, it.Source} }
	counts := map[identity]int{}
	for _, it := range results {
		if it.ID != "" {
			counts[identityOf(it)]++
		}
	}
	keys := make([]string, len(results))
	for i, it := range results {
		keys[i] = rowKey(it, i, it.ID != "" && counts[identityOf(it)] > 1)
	}
	return keys
}

func sameResult(a, b search.Item) bool {
	return a.ID == b.ID && a.Kind == b.Kind && a.Provider == b.Provider && a.Source == b.Source
}

func rowKey(item search.Item, i int, duplicated bool) string {
	switch {
	case item.ID != "" && duplicated:
		return fmt.Sprintf("duplicate:%q:%q:%q:%q:%d:%d", item.Provider, item.Source, item.Kind, item.ID, item.Publication, i)
	case item.ID != "":
		return fmt.Sprintf("id:%q:%q:%q:%q", item.Provider, item.Source, item.Kind, item.ID)
	case item.LearnKey != "":
		return fmt.Sprintf("learn:%d:%q:%q", i, item.Kind, item.LearnKey)
	}
	return fmt.Sprint(i, item.Kind, item.Title)
}

// setResults makes rows the results on screen, and counts a new generation of them.
func (p *Palette) setResults(rows []search.Item) {
	p.results = rows
	p.resultsGen++
	p.keys = nil
}

// resultKeys are the list keys of the results on screen, found once per generation of them.
func (p *Palette) resultKeys() []string {
	if p.keys == nil || len(p.keys) != len(p.results) {
		p.keys = listRowKeys(p.results)
	}
	return p.keys
}

// rowIndex is the index of the result whose list key is key now, or -1 when it is gone.
func (p *Palette) rowIndex(key string) int {
	for i, k := range p.resultKeys() {
		if k == key {
			return i
		}
	}
	return -1
}

// drawRow draws one result row. Its plate follows the cursor; the pointer moving over it chooses it, and a click
// chooses and runs it (interact.go).
func (p *Palette) drawRow(it listItem) {
	data := design.RowData{
		Section: it.section, Title: it.title, Subtitle: it.subtitle, Accessory: it.accessory, Toggle: it.toggle, ToggleOn: it.toggleOn,
		Tile: p.tileData(it), Tone: it.tone, TintTitle: it.tintTitle, Prominent: it.prominent,
		IsSelected: func() bool { return p.isChosen(it.key) }, NoHoverWash: true,
		Disabled: it.disabled, Contextual: it.contextual, ShowEnter: it.enters, Grip: it.grip,
	}
	if it.disabled {
		design.Row(data)
		return
	}
	p.interactiveRow(it, func() { design.Row(data) })
}

// tileData resolves a result's icon: a preview image, else the system icon of its file, else the Lucide icon or
// letters the design tile draws.
func (p *Palette) tileData(it listItem) design.TileData {
	data := design.TileData{Image: it.image, ImageShape: it.imageShape, Icon: it.icon, Glyph: it.glyph, Busy: it.busy}
	if it.filePicture {
		data.Image = it.fileIcon
	} else if it.fileIcon != nil {
		data.FileIcon = it.fileIcon
	}
	if data.Icon == "" {
		data.Icon = it.iconFallback
	}
	return data
}

func imageForAppearance(it search.Item, dark bool) *ui.Bitmap {
	if dark && it.ImageDark != nil {
		return it.ImageDark
	}
	return it.Image
}

// selection identifies the row a keyboard user is on: the view, the query it came from, and the cursor.
type selection struct {
	view            *View
	query           string
	chosen          int
	id, kind, title string
}

// announceChoice tells assistive technology the title of the chosen row whenever the choice moves, so a keyboard user
// hears what is selected (PLAN.md J27). It announces only on a change.
func (p *Palette) announceChoice() {
	it := p.chosenItem()
	if it == nil {
		return
	}
	now := selection{view: p.shownView, query: p.shownQuery, chosen: p.chosen, id: it.ID, kind: it.Kind, title: it.Title}
	if now == p.announced {
		return
	}
	p.announced = now
	ui.Current().Announce(it.Title)
}

// hasStrongSearchMatch lets a matching result take visual priority over an open-ended fallback.
func (p *Palette) hasStrongSearchMatch() bool {
	for _, item := range p.results {
		if !item.QueryFallback && item.MatchTier() >= search.TierExact && item.MatchTier() <= search.TierPrefix {
			return true
		}
	}
	return false
}

// emptyText is the empty state's title and subtitle of a view: its EmptyFn when it has one, its fixed texts otherwise.
func emptyText(v *View) (string, string) {
	if v.EmptyFn != nil {
		return v.EmptyFn()
	}
	return v.EmptyTitle, v.EmptySub
}

// viewHint is the right footer text of a view: its HintFn when it has one, its fixed Hint otherwise.
func viewHint(v *View) string {
	if v.HintFn != nil {
		return v.HintFn()
	}
	return v.Hint
}

// openActionsFromFooter is a click on the footer's Actions hint: it opens the menu as the action-menu key does.
func (p *Palette) openActionsFromFooter() {
	if !p.actionsOpen && len(p.menuActions()) > 0 {
		p.openActionMenu(0)
	}
	p.touch()
}
