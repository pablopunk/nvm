package palette

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/search"
)

// listMode is what a list page shows in place of its rows: placeholders while it loads cold, its empty state, nothing
// while its answer is incomplete, or its rows as a list or a grid.
type listMode struct {
	kind       listModeKind
	title, sub string
}

type listModeKind uint8

const (
	modeNothing listModeKind = iota
	modeCold
	modeEmpty
	modeList
	modeGrid
)

// currentListMode is what the list page v shows now.
func (p *Palette) currentListMode(v *View) listMode {
	loading := p.loadingMore()
	switch {
	case len(p.results) == 0 && loading:
		return listMode{kind: modeCold}
	case len(p.results) == 0 && !p.settled:
		return listMode{kind: modeNothing}
	case len(p.results) == 0:
		title, sub := emptyText(v)
		if title == "" {
			title, sub = "No Results", "Try a different search."
		}
		return listMode{kind: modeEmpty, title: title, sub: sub}
	case v.Grid != nil:
		return listMode{kind: modeGrid}
	}
	return listMode{kind: modeList}
}

// listBody draws the rows of a list page. The list itself is made once per mode: rows arriving, a cursor moving and
// a menu opening change it in place.
func (p *Palette) listBody(v *View) {
	ui.DynamicOn(func() listMode { p.revision(); return p.currentListMode(v) }, func(mode listMode) {
		switch mode.kind {
		case modeCold:
			p.coldLoading(v.Grid)
		case modeEmpty:
			design.EmptyState(design.EmptyData{Title: mode.title, Subtitle: mode.sub})
		case modeGrid:
			p.gridBody(v, v.Grid)
		case modeList:
			p.listRows(v)
		}
	})
}

// listRows draws the list of a page's rows, and the detail of the chosen row beside it.
func (p *Palette) listRows(v *View) {
	c := ui.Current()
	p.followChoice()
	items := ui.NewMemoFunc(func() shownItems { p.revision(); return indexShownItems(p.listItems(c.Theme().Dark)) }, sameShownItems)
	keys := ui.NewMemoFunc(func() []string { return items.Get().keys }, slices.Equal)
	ui.Row().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		list := ui.List(keys, rowKeyIdentity, func(key string, r ui.ListRow) { p.drawRowFollowingItsContent(items, key, r) }).
			RowLabel(func(key string) string { return items.Peek().of(key).title }).
			Style(s.Grow(1), s.Height(s.Fill), s.Padding(p.listPadding(6, 6))).
			Label(viewTitle(v))
		if v.HideInput {
			list.Focusable()
		} else {
			list.KeepFocus()
		}
		list.OnKey(p.onListKey)
		if v.Reorder != nil {
			list.Reorder(func(rows []int, to int) { p.reorderRows(v, items.Peek().keys, rows, to) })
		}
		p.list, p.listView = list, v
		p.revealChoiceAsItMovesOrResizes(list.Element)
		p.detail(v)
	})
}

// revealPoint is what reveals the chosen row: the list's size and the row chosen.
type revealPoint struct {
	size ui.Size
	key  string
}

// revealChoiceAsItMovesOrResizes scrolls the chosen row of list into view as the list resizes, or as the rows or the
// keys choose another row. A row the pointer chose is in view already: the list stays where the user left it.
func (p *Palette) revealChoiceAsItMovesOrResizes(list ui.Element) {
	size := list.Size()
	ui.Watch(func() revealPoint { return revealPoint{size: size.Get(), key: p.chosenKey.Get()} }, func(now, before revealPoint) {
		if now.size != before.size || !p.pointerChose {
			p.revealRow(p.rowOf(p.chosen))
		}
	})
}

// listPadding is the padding of a list or grid: the footer that floats over its bottom takes room there, so a row
// revealed at the bottom shows above the footer.
func (p *Palette) listPadding(top, side float32) func() s.Edges {
	return func() s.Edges {
		p.revision()
		return s.Pad(top, side, top+p.footerOverlayClearance(), side)
	}
}

// detailPadding keeps the detail clear of the footer that floats over its bottom, as the list's padding does.
func (p *Palette) detailPadding() s.Edges {
	p.revision()
	return s.Pad(8, 8, 8+p.footerOverlayClearance(), 2)
}

// onListKey is Enter on a list that has the keyboard, as a view that hides its field gives it: the chosen row runs.
func (p *Palette) onListKey(k ui.KeyEvent) bool {
	if !is(k, 0, ui.KeyEnter) {
		return false
	}
	p.runDefault()
	p.touch()
	return true
}

// followChoice makes the memo of the chosen row's key, and the selector that tells each row whether it is the one, for
// the list or grid made now. They belong to it and go with it, so each page's list makes its own.
func (p *Palette) followChoice() {
	p.chosenKey = ui.NewMemo(func() string { p.revision(); return p.chosenListKey() })
	p.chosenRow = ui.NewSelector[string](p.chosenKey)
}

// chosenListKey is the list key of the chosen row, or "" without one.
func (p *Palette) chosenListKey() string {
	if p.strip.focused || p.chosen < 0 || p.chosen >= len(p.results) {
		return ""
	}
	return p.resultKeys()[p.chosen]
}

// isChosen reports whether the row of key is the chosen one, following only that answer.
func (p *Palette) isChosen(key string) bool {
	return p.chosenRow != nil && p.chosenRow.Is(key)
}

// detailKey is what makes the chosen row's detail anew: whether it shows, and the row it is of.
type detailKey struct {
	shown bool
	key   string
	gen   uint64
}

// detail draws the side pane of the chosen row beside the list, when the row has one (showDetail).
func (p *Palette) detail(v *View) {
	ui.DynamicOn(func() detailKey {
		p.revision()
		it := p.chosenItem()
		if !p.showDetail(v, it) {
			return detailKey{}
		}
		return detailKey{shown: true, key: p.chosenListKey(), gen: p.resultsGen}
	}, func(key detailKey) {
		it := p.chosenItem()
		if !key.shown || it == nil || it.Detail == nil {
			return
		}
		k := design.Tokens()
		detailColumn(v).Style(s.Height(s.Fill), s.Padding(p.detailPadding)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Padding(14), s.Radius(12), s.Background(k.Wash), s.BorderWidth(1), s.BorderColor(k.Lo.Alpha(0.5)), s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: k.Lo, Inset: true})).Children(func() {
				it.Detail(p)
			})
		})
	})
}

// sidePreviewMinWidth and sidePreviewWidthPercent size the detail of a side-preview list, as 1.x's side-preview card
// does: at least 300 points, and 40% of the pane when that is wider.
const (
	sidePreviewMinWidth     = 300
	sidePreviewWidthPercent = 40
	narrowDetailWidth       = 320
)

// detailColumn is the column of a chosen row's detail. A side-preview list sizes the detail beside its rows, and any
// other list keeps the detail at its narrow width.
func detailColumn(v *View) ui.Element {
	if v.Presentation == SidePreview {
		return ui.Column().Style(s.Width(s.Percent(sidePreviewWidthPercent)), s.MinWidth(sidePreviewMinWidth))
	}
	return ui.Column().Style(s.Width(narrowDetailWidth))
}

// showDetail reports whether the chosen row's side pane is drawn. A view that streams rows from providers decides it
// only when the list is settled or the user chose the row; in between it keeps the last decision, so rows that
// arrive while the user types cannot open or close the pane.
func (p *Palette) showDetail(v *View, it *search.Item) bool {
	has := it != nil && it.Detail != nil
	if v.Providers == nil || p.settled || p.choicePinned {
		p.detailOpen = has
	}
	return has && p.detailOpen
}

// footerOverlayClearance is the room the floating footer takes at the bottom of the rows; only where the footer floats
// over the list.
func (p *Palette) footerOverlayClearance() float32 {
	if _, embedded := p.win.(sideWindow); embedded || p.cur().sideNow() != nil {
		return 0
	}
	return design.FooterClearance
}
