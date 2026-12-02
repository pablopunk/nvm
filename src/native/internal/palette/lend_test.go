package palette

import "testing"

// lendHarness is a palette on a page above the root that survives a hide, with a typed query, counting the host's and
// the page's hide hooks.
func lendHarness(t *testing.T) (*harness, *int) {
	t.Helper()
	hooks := 0
	var ran []string
	h := newHarness(t, rowsView("Root", &ran, "Alpha"), true, func(o *Options) {
		o.OnHiding = func() { hooks++ }
		o.OnHide = func() { hooks++ }
	})
	page := rowsView("Chat", &ran, "Message")
	page.SurvivesHide = true
	page.OnHide = func() { hooks++ }
	h.p.Push(page)
	h.frame()
	h.typeText("draft")
	return h, &hooks
}

// Lending the keyboard hides the window and ends nothing; taking it back shows the same page, query and keyboard.
func TestLendingTheKeyboardKeepsThePageAndTakesItBack(t *testing.T) {
	h, hooks := lendHarness(t)
	lease, ok := h.p.LendKeyboard()
	if !ok || h.win.IsVisible() {
		t.Fatalf("LendKeyboard = %v; the window is visible: %v", ok, h.win.IsVisible())
	}
	if *hooks != 0 {
		t.Fatalf("lending ran %d hide hooks; want none", *hooks)
	}
	h.p.ReclaimKeyboard(lease)
	h.frame()
	if !h.win.IsVisible() || !h.win.IsFocused() {
		t.Fatal("the palette is not presented again with the keyboard")
	}
	if h.p.cur().Title != "Chat" || h.p.Query() != "draft" || *hooks != 0 {
		t.Fatalf("after taking it back: page %q, query %q, hooks %d", h.p.cur().Title, h.p.Query(), *hooks)
	}
}

// A palette that is not presented has no keyboard to lend.
func TestAHiddenPaletteLendsNothing(t *testing.T) {
	h, _ := lendHarness(t)
	h.p.Hide()
	if _, ok := h.p.LendKeyboard(); ok {
		t.Fatal("a hidden palette lent the keyboard")
	}
}

// A hide while the keyboard is lent ends the summon, so the palette is not shown again.
func TestAHideWhileLentIsNotUndone(t *testing.T) {
	h, _ := lendHarness(t)
	lease, _ := h.p.LendKeyboard()
	h.p.Hide()
	h.p.ReclaimKeyboard(lease)
	if h.win.IsVisible() {
		t.Fatal("taking the keyboard back showed a palette that was hidden")
	}
}

// The summon shortcut while the keyboard is lent opens a new summon, which taking the keyboard back leaves alone.
func TestASummonWhileLentIsLeftAlone(t *testing.T) {
	h, _ := lendHarness(t)
	lease, _ := h.p.LendKeyboard()
	h.p.Toggle()
	shown := h.win.shows
	h.p.ReclaimKeyboard(lease)
	if h.win.shows != shown {
		t.Fatal("taking the keyboard back showed the palette a second time")
	}
}

// The focus loss the lend causes does not hide the palette once it is presented again.
func TestTheLendsFocusLossDoesNotHideThePaletteTakenBack(t *testing.T) {
	h, _ := lendHarness(t)
	lease, _ := h.p.LendKeyboard()
	h.p.DismissOnBlur()
	h.clock.AwaitTimers(1)
	h.p.ReclaimKeyboard(lease)
	passGrace(t, h)
	if !h.win.IsVisible() {
		t.Fatal("the lend's focus loss hid the palette taken back")
	}
}
