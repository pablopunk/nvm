package palette

import (
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

var rootPlaceholders = []string{"Watcha gonna do?", "I cannot do that... Oh, nevermind.", "Make it happen."}

// View draws the palette in the window. It is the content of the window the host creates, and runs once: the page on
// top is made again when it changes, and what changes on a page follows the palette's revision (revision.go).
func (p *Palette) View() {
	c := ui.Current()
	p.startFrames()
	c.Root().Style(s.Background(s.Transparent))
	ui.Themed(func() *ui.Theme { return paletteTheme(c) }).Style(s.Width(s.Fill), s.Height(s.Fill)).
		TabStop(false).Ref(&p.root).OnKey(p.onKey).Children(func() {
		design.PalettePane(p.pages)
		p.actionPanels()
	})
}

// paletteTheme is the window's theme with a transparent background, so the pane's glass shows.
func paletteTheme(c *ui.Context) *ui.Theme {
	theme := design.WindowTheme(os.Getenv("NVM_THEME") == "dark" || c.Theme().Dark)
	theme.Background = s.Transparent
	return theme
}

// pageKey is what makes the page on top anew: the view, whether it can go back, and the placeholder a show picked.
type pageKey struct {
	view        *View
	back        bool
	placeholder int
}

func (p *Palette) pageKey() pageKey {
	p.revision()
	v := p.cur()
	key := pageKey{view: v, back: len(p.stack) > 1}
	if v.Presentation == Root && v.Placeholder == "" {
		key.placeholder = p.phIndex
	}
	return key
}

// pages makes the page on top, and makes it again whenever another page comes on top.
func (p *Palette) pages() {
	ui.DynamicOn(p.pageKey, func(key pageKey) { p.page(key.view) })
}

// page is one page of the stack: its header, its rows or body beside its side, and its footer.
func (p *Palette) page(v *View) {
	p.wantFocus = p.wantFocus || p.ownsKeyboard()
	if p.drawsWindowHeader() {
		p.windowHeader(v)
	}
	p.header(v)
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
		p.splitBody(v, func() {
			if v.Body != nil {
				p.drawBody(v)
				return
			}
			p.listBody(v)
		})
	})
	ui.Show(func() bool { p.revision(); return v.Body != nil || v.sideNow() != nil }, func() {
		ui.Box().Style(s.Height(design.FooterClearance))
	})
	p.footer(v)
}

// header is the top of the pane: the search field and the notices under it. A page that draws its own input has no
// search field, only the notices, unless it also hides its field and keeps its title row.
func (p *Palette) header(v *View) {
	if (v.Input != nil && !v.HideInput) || (p.drawsWindowHeader() && v.HideInput) {
		p.noticeRow()
		return
	}
	p.searchRow(v)
	p.noticeRow()
	if v.ContextLine != "" {
		listContext(v.ContextLine)
	}
	p.widgetStrip(v)
	design.Etched()
}

func listContext(text string) {
	k := design.Tokens()
	line := ui.Row().Style(s.Margin(0, design.Inset, design.Inset), s.Padding(design.Inset, design.ControlPad), s.Radius(design.ControlRadius))
	design.Lens(line, k).Children(func() {
		ui.Text(text).Style(s.FontSize(12), s.TextColor(k.Secondary), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
	})
}

// searchRow is the field at the top of the pane; the design package draws it over the query's buffer. A view that
// hides its field shows its title there, which follows TitleFn.
func (p *Palette) searchRow(v *View) {
	data := design.SearchData{
		HideInput: v.HideInput,
		Buffer:    &p.query.buffer,
		Input:     &p.query.input,
		Concealed: v.Concealed,
		OnKey:     p.onSearchInputKey,
		OnChange:  p.onSearchChange,
		OnSubmit:  p.onSearchSubmit,
	}
	if len(p.stack) > 1 {
		data.OnBack = p.Pop
	} else {
		data.ShowAIHint = p.showsAIHint
	}
	if v.HideInput {
		ui.DynamicOn(func() string { p.revision(); return viewTitle(v) }, func(title string) {
			data.Title = title
			design.SearchRow(data)
		})
		return
	}
	data.PlaceholderNow = func() string { p.revision(); return p.placeholderOf(v) }
	data.IsConcealed = func() bool { p.revision(); return v.Concealed }
	design.SearchRow(data)
	p.searchView = v
}

// placeholderOf is the hint of v's search field as v names it now, such as the field a form is editing, or one of the
// root's hints.
func (p *Palette) placeholderOf(v *View) string {
	if v.Placeholder != "" {
		return v.Placeholder
	}
	if v.Presentation == Root {
		return rootPlaceholders[p.phIndex%len(rootPlaceholders)]
	}
	return viewTitle(v)
}

// showsAIHint reports whether the root shows the "Tab to ask AI" chip: its field holds text.
func (p *Palette) showsAIHint() bool {
	p.query.buffer.Edits()
	p.revision()
	return strings.TrimSpace(p.queryText()) != ""
}

// viewTitle is the title of a view: its TitleFn when it has one, its Title otherwise.
func viewTitle(v *View) string {
	if v.TitleFn != nil {
		return v.TitleFn()
	}
	return v.Title
}
