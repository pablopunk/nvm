package palette

import (
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Window is the window the palette draws into and shows. The host's window implements it.
type Window interface {
	// Update runs fn on the UI thread, then redraws. It is safe from any goroutine.
	Update(fn func())
	Show()
	Hide()
	IsVisible() bool
	// IsFocused reports whether the window has the keyboard. A visible window without it is one another window took the
	// keyboard from, which the summon shortcut brings forward rather than hides.
	IsFocused() bool
	Size() (width, height int)
	SetPosition(x, y int)
	// Focus gives the window the keyboard.
	Focus()
}

// Options are what the shell needs from its host.
type Options struct {
	// Root is the first level of the stack.
	Root *View
	// Clock measures the search budgets of the view coordinators.
	Clock platform.Clock
	// Synchronous runs the providers in the calling goroutine, so a query's rows are complete when it returns.
	// The goldens and the benchmarks use it; the app does not.
	Synchronous bool
	// Position returns where the window's top left corner goes for a window of w by h.
	Position func(w, h int) (x, y int)
	// Icon returns the decoded picture a row shows for a file, or nil when it has none. picture is true for a thumbnail of
	// the file's content, which fills the row's tile like an image; otherwise the bitmap is the file's system icon.
	Icon func(path string) (bitmap *ui.Bitmap, picture bool)
	// AskAI returns the view that Tab opens at the root for the query. typed is true only when the human edited the
	// search field since anything else, such as an extension's SetQuery, last put text there. Nil disables Tab.
	AskAI func(q string, typed bool) *View
	// OnShow runs each time the palette is shown, after its state is reset; the host loads what its rows need.
	OnShow func()
	// OnPresented runs after a newly shown window reveals its fresh content frame.
	OnPresented func()
	// OnNavigation reports the category of each newly presented stack destination.
	OnNavigation NavigationCallback
	// OnHiding runs first in each hide, by any route, before the window hides: the host ends what must not outlive the
	// summon. It may run more than once per show, so it must be idempotent and must not block.
	OnHiding func()
	// OnHide runs each time the palette is hidden, by any route; the host stops what only a visible palette needs.
	// It may run more than once per show, so it must be idempotent.
	OnHide func()
	// History remembers the queries submitted at the root and recalls them with ArrowUp and ArrowDown. Nil
	// disables it.
	History *QueryHistory
	// Learner ranks and records the rows that carry a LearnKey. Nil disables learning.
	Learner search.Learner
	// Focus gives the keyboard back to the window that had it when the palette was shown, when the palette hides
	// without an action that chose its own destination. Nil disables it.
	Focus platform.Focus
	// Feedback shows a message raised while the palette is hidden, where it outlives the hide, as 1.x's HUD does. Nil
	// drops such messages.
	Feedback func(f Feedback)
	// DragRow draws a row or grid cell whose item carries DragPaths: the host wraps draw in an element that a press
	// dragging it turns into a native drag of the files, and returns that element. The palette takes the element as
	// the row's click target. Nil draws the row as it is. The palette itself does not import the OS transfer package.
	DragRow func(src DragSource, draw func()) ui.Element
	// Resize sizes the window for a presentation when the top view asks for another size (see desiredSize). Nil keeps
	// the window's size.
	Resize func(width, height int)
	// Layout is how the palette sits in its window; the zero value is the launcher panel.
	Layout WindowLayout
}

// DragSource is the files a row drags out: their paths, and the file whose picture the drag shows. An empty Image
// means the first path.
type DragSource struct {
	Paths []string
	Image string
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): ui.Selection is gone: a multiple selection is a *ui.Set[K] (ui.NewSet[K]()) given to the collection's .SelectMany, one row a *ui.Signal[K] given to .Select
// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// Palette is the shell: one window, a stack of views, the search of the view on top, and the action menu.
type Palette struct {
	gridWindowWidth float32
	gridPaneWidth   float32
	defaultEnter    *defaultEnterIntent
	presented       presentedChoice
	actionSequence  uint64
	activation      *activation // the row activation whose action is running now, or nil
	actionPending   bool
	openingView     *View
	actionQuery     string
	opts            Options
	navigation      navigationState
	win             Window
	// refresh holds the queries background sources asked the palette to search again.
	refresh searchRefresher

	stack []*View
	// entryBoundary is the first view opened by an independent shortcut. Escape at that view
	// returns focus instead of exposing the root underneath it.
	entryBoundary int
	query         queryState
	// draftTainted is the field's taint when a history walk began, so ending the walk restores it.
	draftTainted  bool
	results       []search.Item
	chosen        int
	choicePinned  bool
	choiceLost    bool
	rowsVersion   uint64
	choiceVersion uint64
	// pointerChose is set when the pointer moved the cursor in this frame, so the footer reveal leaves the scroll alone.
	pointerChose bool
	list         ui.ListState
	footerReveal footerRevealState
	listChoice   ui.Selection[string]
	input        ui.Handle
	interact     interactionState // pointer and click state of rows and cells, see interact.go
	// focusList is set while the view on top hides its field and its list must take the keyboard when it is built.
	focusList bool

	actionsOpen  bool
	actChosen    int
	menuQuery    string
	menuSnapshot []search.Action
	// menuSource is the action set the open menu was built from, hidden actions included. The menu lists it and its
	// shortcuts resolve against it, so a key runs the action the menu shows.
	menuSource []search.Action
	menuOwner  string
	// menuActionsVersion is the page's ActionsVersion when the menu's actions were built.
	menuActionsVersion string
	menuRanked         []search.Action
	menuRankedQuery    string
	menuInput          ui.Handle
	menuScroll         ui.ScrollState
	menuReveal         bool
	menuPointer        pointerAt

	notice *Notice
	// returnTo is the window the keyboard goes back to when the palette hides, captured when it was shown.
	returnTo *platform.FocusTarget
	// summoned is the window that had the keyboard before the palette was last shown. Unlike returnTo it survives the
	// hide, because an action that chooses where the keyboard goes clears returnTo first.
	summoned *platform.FocusTarget
	// shows counts the times the palette was shown, so a delayed dismissal can tell it was shown again.
	shows int
	// hides counts the hides by any route, so a keyboard lent away is not taken back after the summon ended.
	hides         int
	revealFrame   int
	revealWaiting bool
	// announcedNotice is the alert assistive technology was last told about.
	announcedNotice *Notice
	phIndex         int
	// settled is false while the providers of the shown query are still answering: the list then shows the
	// rows it has, and no empty state. pending is true while a provider reports a call in flight (View.Pending
	// covers the views that are not provider-backed).
	settled bool
	// detailOpen is whether the side pane of the chosen row was open when the list last settled. While providers are
	// still answering, rows arrive and the top row changes under the user's typing; the pane follows the row only at
	// rest, so a late row never makes the layout flash between a list and a split.
	detailOpen bool
	pending    bool
	shownView  *View
	shownQuery string
	// pushes counts the views pushed, so an action can tell whether it opened one.
	pushes int
	// running is the title of the action that is running, which titles the toasts it raises.
	running string
	// announced is the selection assistive technology was last told about.
	announced selection
	// searchSpan is the search field's selection as the last frame drew it, and edge the arrow the field let go of
	// at its end, which the next frame acts on (keys_arrows.go).
	searchSpan [2]int
	// searchSpanVersion is the query buffer's version that frame read: the span holds only while it is current.
	searchSpanVersion uint64
	// searchFocused is whether the search field has the keyboard focus in the frame being built, and searchFocusedLast
	// whether it had it in the frame before.
	searchFocused, searchFocusedLast bool
	edge                             searchEdge
	// blurred is set from a focus loss until its grace passes (blur.go). dialogs counts the native dialogs that have the
	// keyboard for the palette (dialog.go); the palette stays open while one does.
	blurred bool
	dialogs atomic.Int32
	// windowWidth and windowHeight are the size the window was last resized to for a presentation (split.go).
	windowWidth, windowHeight int
}

// presentedChoice identifies the selected row in the last rendered frame.
type presentedChoice struct {
	view *View
	// row is set when a row was drawn chosen; without one, the page's own actions apply, as for an empty state.
	row                    bool
	query, id, kind, title string
	provider, source       string
	publication, version   uint64
	invalid                bool
	shows                  int
	chosen                 int
	action                 search.Action
	actions                []search.Action
	hasAction              bool
	learnKey               string
}

// identity is the drawn row as uniqueRowIndex finds it among later rows.
func (c presentedChoice) identity() search.Item {
	return search.Item{ID: c.id, Kind: c.kind, Provider: c.provider, Source: c.source}
}

type defaultEnterIntent struct {
	view  *View
	query string
	gen   int
	shows int
}

// New returns a palette whose stack holds only the root. Attach gives it its window before it is shown.
func New(opts Options) *Palette {
	return &Palette{opts: opts, stack: []*View{opts.Root}, navigation: navigationState{generation: 1}}
}

// Attach gives the palette the window it draws into and shows.
func (p *Palette) Attach(w Window) { p.win = w }

// Query returns the text of the search field (search.Host).
func (p *Palette) Query() string { return p.queryText() }

// queryText is the search field's text.
func (p *Palette) queryText() string { return p.query.text() }

// SetQuery replaces the text of the search field and searches again (search.Host).
func (p *Palette) SetQuery(q string) {
	p.replaceQuery(q)
	p.search()
}

// replaceQuery puts text the palette did not type into the search field, with the caret after its last rune. The
// text is there to be continued, as a field's value is in Electron, so typing appends to it.
func (p *Palette) replaceQuery(q string) {
	p.query.setByHost(q)
}

// clearQuery empties the search field as navigation and reopening do: what the human types next is theirs.
func (p *Palette) clearQuery() {
	p.query.setByHost("")
	p.draftTainted = false
}

// queryTypedByHuman reports whether the search field holds text the human typed or edited since the host last set it.
func (p *Palette) queryTypedByHuman() bool {
	return strings.TrimSpace(p.queryText()) != "" && p.query.typed()
}

// Choose moves the cursor to row i, clamped to the rows that exist.
func (p *Palette) Choose(i int) { p.choose(i) }

// OpenActionMenu opens the action menu of the chosen row with the action at index chosen selected.
func (p *Palette) OpenActionMenu(chosen int) {
	p.openActionMenu(chosen)
}

// Settled reports whether the rows on screen are the complete answer to the shown query.
func (p *Palette) Settled() bool { return p.settled }

// Top returns the view on top of the stack.
func (p *Palette) Top() *View { return p.cur() }

// Results returns the rows on screen.
func (p *Palette) Results() []search.Item { return p.results }

// Chosen returns the index of the row the cursor is on.
func (p *Palette) Chosen() int { return p.chosen }

// choose moves the cursor to row i from the keyboard or a program, and scrolls the row into view.
func (p *Palette) choose(i int) {
	p.defaultEnter = nil
	p.choicePinned = true
	p.choiceVersion = p.rowsVersion
	p.clampChoice(i)
	p.scrollChoiceIntoView()
}

// choosePointed moves the cursor to the row under a moving pointer. The pointer chose a row it can already see, so
// the list never scrolls for it: hovering the last or first visible row leaves the offset alone.
func (p *Palette) choosePointed(i int) {
	p.defaultEnter = nil
	p.choicePinned = true
	p.choiceVersion = p.rowsVersion
	p.clampChoice(i)
	p.pointerChose = true
}

func (p *Palette) clampChoice(i int) {
	p.chosen = p.enabledNear(max(0, min(i, len(p.results)-1)), i)
}

func (p *Palette) scrollChoiceIntoView() {
	if len(p.results) > 0 {
		p.list.ScrollIntoView(p.rowOf(p.chosen))
	}
}

// rowOf returns the list row that holds row i: a grid puts Columns rows on each of its rows.
func (p *Palette) rowOf(i int) int {
	if g := p.cur().Grid; g != nil {
		return i / max(g.Columns, 1)
	}
	return i
}

// enabledNear returns the nearest row to i that the keyboard may choose, looking the way the choice moved (from the
// request). A list with no enabled row keeps i.
func (p *Palette) enabledNear(i, requested int) int {
	step := 1
	if requested < p.chosen {
		step = -1
	}
	for at := i; at >= 0 && at < len(p.results); at += step {
		if !p.results[at].Disabled {
			return at
		}
	}
	return i
}
