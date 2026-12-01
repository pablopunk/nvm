package palette

import (
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/search"
)

// progressRows are two settings rows; the second says how far a download is and offers actions named in actions.
func progressRows(percent int, actions ...string) []search.Item {
	download := search.Item{ID: "engine", Title: "Transcription", Subtitle: "Downloading: " + strconv.Itoa(percent) + "%"}
	for _, title := range actions {
		download.Actions = append(download.Actions, search.Action{Title: title, Dismiss: search.DismissNever, Run: func(search.Host) {}})
	}
	microphone := search.Item{ID: "microphone", Title: "Microphone", Actions: []search.Action{{Title: "Next Microphone", Run: func(search.Host) {}}}}
	return []search.Item{microphone, download}
}

// A page whose refresh only changes what its rows say keeps the chosen row and its open action menu on every tick. A
// refresh that changes the row's actions closes the menu, since it lists actions that are gone.
func TestARefreshThatOnlyChangesRowTextKeepsTheChoiceAndTheOpenMenu(t *testing.T) {
	percent, actions := 10, []string{"Switch", "Download"}
	page := &View{Title: "Dictation Settings", Search: func(string) []search.Item { return progressRows(percent, actions...) }}
	h := newHarness(t, &View{Title: "Root"}, true)
	h.p.Push(page)
	h.p.Choose(1)
	h.key(ui.Cmd, ui.KeyK)
	if !h.p.actionsOpen {
		t.Fatal("action menu did not open")
	}
	for _, tick := range []int{20, 30, 30} {
		percent = tick
		h.p.Refresh()
		h.win.drain()
		if h.p.Chosen() != 1 || !h.p.actionsOpen || h.p.Results()[1].Subtitle != "Downloading: "+strconv.Itoa(tick)+"%" {
			t.Fatalf("tick %d: chosen %d, menu open %t, subtitle %q; want the row kept with its menu open and new text",
				tick, h.p.Chosen(), h.p.actionsOpen, h.p.Results()[1].Subtitle)
		}
	}
	actions = []string{"Switch", "Retry Download"}
	h.p.Refresh()
	h.win.drain()
	if h.p.actionsOpen {
		t.Fatal("the menu stayed open over actions the refresh replaced")
	}
}

// An action whose payload changed is a new action: the open menu closes, since its cached action would act on the old
// payload, such as a microphone list that changed.
func TestARefreshThatChangesAnActionPayloadRebuildsTheActions(t *testing.T) {
	row := func(payload string) []search.Item {
		return []search.Item{{ID: "microphone", Title: "Microphone", Actions: []search.Action{{Title: "Next Microphone", Payload: payload}}}}
	}
	if !sameRowsAndActions(row(`["default"]`), row(`["default"]`)) {
		t.Fatal("the same payload counted as a change")
	}
	if sameRowsAndActions(row(`["default"]`), row(`["default","usb"]`)) {
		t.Fatal("a new payload kept the cached actions")
	}
}
