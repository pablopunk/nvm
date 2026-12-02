package app

import (
	"errors"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

var summonedEditor = platform.SelectionSource{AppName: "Editor", AppID: "editor", PID: 7, LaunchedAt: "1", WindowTitle: "Draft"}

// A summon holds the field the palette opened over and reads nothing from it: no read, no clipboard change.
func TestASummonHoldsTheFieldAndReadsNothing(t *testing.T) {
	set := fake.NewSet()
	set.SelectionSources.Focus(summonedEditor, "private words")
	if err := set.Clipboard.WriteText("keep me"); err != nil {
		t.Fatal(err)
	}
	p := &App{ports: set.Ports()}

	p.beginSelectionSummon(fake.FrontApp(summonedEditor))
	summon, err := p.aiSelection().Current()

	if err != nil || summon.Source != summonedEditor {
		t.Fatalf("recorded %+v, %v; want the editor", summon, err)
	}
	if holds := set.SelectionSources.Holds(); len(holds) != 1 || holds[0].Reads() != 0 {
		t.Fatalf("the summon read the field: %d holds", len(holds))
	}
	if clip, _ := set.Clipboard.ReadText(); clip != "keep me" || len(set.SelectedText.Requests()) != 0 {
		t.Fatalf("the summon touched the clipboard (%q) or sent a copy", clip)
	}
}

// The palette's hide ends the summon: its field goes and the AI sees no source.
func TestTheEndOfASummonLetsTheFieldGo(t *testing.T) {
	set := fake.NewSet()
	set.SelectionSources.Focus(summonedEditor, "words")
	p := &App{ports: set.Ports()}
	p.beginSelectionSummon(fake.FrontApp(summonedEditor))
	if _, err := p.aiSelection().Current(); err != nil {
		t.Fatal(err)
	}
	p.endSelectionSummon()
	hold := set.SelectionSources.Holds()[0]
	for deadline := time.Now().Add(2 * time.Second); !hold.Released(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the hide kept the field held")
		}
	}
	if _, err := p.aiSelection().Current(); !errors.Is(err, selection.ErrNoRecordedSource) {
		t.Fatalf("Current after the hide = %v", err)
	}
}

// Without the targeted read capability nothing is held and read_selection is neither offered nor named in the prompt.
func TestWithoutTheCapabilityTheSelectionIsNotOffered(t *testing.T) {
	set := fake.NewSet()
	var others []platform.Capability
	for _, capability := range platform.AllCapabilities() {
		if capability != platform.CapabilitySelectionTargetedRead {
			others = append(others, capability)
		}
	}
	set.Capabilities = platform.NewCapabilities(others...)
	set.SelectionSources.Focus(summonedEditor, "words")
	p := &App{ports: set.Ports()}
	p.beginSelectionSummon(fake.FrontApp(summonedEditor))
	if p.aiSelection() != nil || p.conversationOffers().SelectionRead || len(set.SelectionSources.Holds()) != 0 {
		t.Fatalf("selection offered without the capability: holds %d", len(set.SelectionSources.Holds()))
	}
}
