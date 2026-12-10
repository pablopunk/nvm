package palette

import (
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/diag/analytics"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Presentation says how a view is shown. Stacked is the zero value: a view pushed above the root. Root is the
// palette's first level. Preview and SidePreview are views shown beside the list; the shell carries the
// setting, and drawing them is the work of the extension views (PLAN.md WP3.3).
type Presentation int

const (
	Stacked Presentation = iota
	Root
	Preview
	SidePreview
)

// View is one level of the navigation stack. Either Search (answered on the UI thread, for views that read live
// state) or Providers (answered off the UI thread, through the view's coordinator) supplies the rows; a View
// with Body draws its own content in place of the list.
type View struct {
	Title   string
	TitleFn func() string
	// Subtitle is the line under the title of a companion window. The launcher does not draw it.
	Subtitle     string
	Placeholder  string
	Presentation Presentation
	// Category overrides the inferred navigation category when it is a canonical page-view value.
	Category              analytics.PageView
	navigationPlaceholder bool

	Search    func(q string) []search.Item
	Providers func() []search.Provider
	coord     *search.Coordinator

	// Body replaces the result list (chat, editor, emoji grid, forms). It runs once each time the view becomes the
	// page on top, as a component does: what changes after that is bound to signals or made in ui.Dynamic.
	Body func(h search.Host)
	// FitBody keeps a short custom input and its footer together in the launcher.
	FitBody       bool
	fitBodyHeight int
	// ContextLine shows passive context below a list's search field.
	ContextLine string
	// Widgets is the strip of glanceable cards under the search field while it is empty, as the root shows.
	Widgets *WidgetStrip
	// Grid lays the rows out as cells instead of a list. Rows keep their actions, the action menu and the footer.
	Grid *Grid
	// Limit is how many rows the view keeps from its providers. Zero means search.DefaultLimit.
	Limit int
	// Flat lists the rows in score order with no section labels, as 1.x's root list does.
	Flat bool
	// Tiered ranks typed queries by match tier, then class and usage (search.Options.Tiered).
	Tiered bool
	// SingleSnapshot keeps the rows of each typed result, and their order, until the query changes; refreshes update
	// the content of those rows in place. The empty query is not fixed.
	SingleSnapshot bool
	// revalidateShown asks for one more refresh of the typed query on screen once its first result is shown.
	revalidateShown bool
	// OnSubmit receives the input text when Enter is pressed in a Body view.
	OnSubmit  func(q string)
	HideInput bool
	// Concealed masks the search field's text while the view is open, for a secret such as a password. The query is
	// never remembered or learned while it is set.
	Concealed            bool
	EmptyTitle, EmptySub string
	// EmptyFn, when set, gives the empty state's title and subtitle instead of EmptyTitle and EmptySub; it is read on
	// every change of the palette and on Redraw, so a view's empty state can change as its index fills.
	EmptyFn   func() (title, sub string)
	KeepQuery bool          // do not clear the input on Enter
	Status    func() string // not drawn; kept for the views that set it
	// Footer is the left footer text when the view follows its chosen row, such as the picker's character name.
	// It receives the chosen row, or nil without one, and replaces the title.
	Footer func(chosen *search.Item) string
	Hint   string // right footer text
	// HintFn, when set, gives the right footer text instead of Hint; it is read as EmptyFn is.
	HintFn func() string
	// HintReplacesActions keeps Hint as the footer's right text on a Body page that has actions, so the page names its own
	// keys instead of the Actions key.
	HintReplacesActions bool
	ExtensionID         string
	OnDataChanged       func()
	OnLeave             func()
	// OnReveal runs when a page above this one is popped and this page is the top again, after it has shown its rows.
	OnReveal func()
	// OnHide runs on every page of the stack when the palette hides. The pages stay on the stack until the next Show,
	// so a question waiting for an answer can end at once.
	OnHide func()
	// Loading reports a cold load or refresh. Cold loads show placeholders; refreshes keep cached rows interactive.
	Loading func() bool
	// Pending reports that the view's second batch is still in flight, such as the answer to an onSearchChange call the
	// host has started. It is read as EmptyFn is: while it holds, the palette shows a loading placeholder after the
	// rows, which never takes the choice.
	Pending func() bool
	// Accessory is the view's filter, such as a category: a button in the footer that names the current option and opens
	// a menu of the options. The search field has no control of its own. Its change is passed to OnChange.
	Accessory *Accessory
	// Reorder, when set, lets the user drag a list's rows to another place while the search field is empty. It gets
	// the ids of the rows in their new order and the id of the row dragged; the page puts its rows in that order.
	Reorder func(order []string, moved string)
	// SelectID names the row to choose once the view's rows first show, such as an item the extension selected.
	SelectID string
	// OnKey sees the keys the focused element left before the list and the action menu do; it returns true when it used
	// k.
	OnKey func(h search.Host, k ui.KeyEvent) bool
	// OnEscape sees Escape before the palette clears the query, leaves the page or hides. It returns true when the page
	// used the key, such as to stop a reply in flight.
	OnEscape func() bool
	// SurvivesHide keeps the page open across a hide, as Electron keeps the last live AI chat: the next summon shows it
	// and the pages pushed above it are dropped. Every other page is left when the palette hides.
	SurvivesHide bool
	// Input, when set, is where the Body keeps (with Ref) a text input it draws itself, as a chat's composer does. The
	// palette then draws no search row, focuses this input instead of its own, and the Body keeps the text.
	Input *ui.Element
	// Actions, for a Body page, is its action menu, built each time the menu opens or a key is checked. An action with a
	// Key runs while the page is on top, as a row's shortcut does.
	Actions func() []search.Action
	// ActionsVersion, when set, names the state a Body page's actions were built from, such as the question a Show Full
	// Request opens. When it changes while the action menu is open, the menu is built again from Actions, so a row built for
	// the earlier state is never run.
	ActionsVersion func() string
	// Primary is the page action kept in the footer: primary for a Body page, beside the selected row action for lists.
	// Forms use it for submission while Enter continues to edit the selected field. Nil leaves the footer to Hint.
	Primary func() *design.KeyHint
	// FooterControl draws an optional control in the footer, and FooterPrimary runs its primary action on click.
	FooterControl        func()
	FooterControlVisible func() bool
	FooterPrimary        func()
	// Side, when it returns a side, draws that page beside this one as a split: this page's body on one half, the side on
	// the other (1.x's builder workspace). It is read as EmptyFn is, so a view shows a side only in some states, and the
	// side takes the keys while it has the focus (side.go).
	Side func() *Side
	// OnActive reports whether the view is the page on top of a shown palette. It is called when the view is pushed
	// or covered, when the palette shows or hides, and when the view is the top page at either. A covered or hidden
	// view must stop what only a visible page may do, such as a camera.
	OnActive func(active bool)
}

// Grid lays a view's rows out as cells, Columns to a row, as the emoji picker does. The cells share the pane's
// width equally, so the grid fills the pane. The palette moves the choice in two dimensions with the arrows, Home,
// End, Page Up and Page Down, draws each cell's plate, selection and clicks, and labels the cell with the row's
// title. Cell draws what a cell shows and nothing else.
type Grid struct {
	Columns int
	// Compact omits title placeholders for glyph-only grids.
	Compact    bool
	CellHeight float32
	// ImageAspectRatio sizes media cells from the measured grid width.
	ImageAspectRatio float32
	Cell             func(it search.Item)
}

// Accessory is a view's filter: a footer button that opens a native popup menu of the options, with a check mark on the
// current one.
// Choosing an option makes it the value and reports it to OnChange.
type Accessory struct {
	Value    string
	Options  []AccessoryOption
	OnChange func(value string)
}

// AccessoryOption is one choice of an Accessory.
type AccessoryOption struct {
	Title string
	Value string
}

// Label is the accessory's current option title, or "" when no option matches its value.
func (a *Accessory) Label() string {
	for _, option := range a.Options {
		if option.Value == a.Value {
			return option.Title
		}
	}
	return ""
}

// Titles are the option titles in order, for the menu the picker opens.
func (a *Accessory) Titles() []string {
	titles := make([]string, 0, len(a.Options))
	for _, option := range a.Options {
		titles = append(titles, option.Title)
	}
	return titles
}

// SelectedIndex is the index of the option whose value is the current value, or -1 when none is.
func (a *Accessory) SelectedIndex() int {
	for i, option := range a.Options {
		if option.Value == a.Value {
			return i
		}
	}
	return -1
}

// Choose makes the option at index the value and reports it to OnChange. An index with no option changes nothing.
func (a *Accessory) Choose(index int) {
	if index < 0 || index >= len(a.Options) {
		return
	}
	a.Value = a.Options[index].Value
	if a.OnChange != nil {
		a.OnChange(a.Value)
	}
}
