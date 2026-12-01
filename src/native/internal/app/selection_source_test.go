package app

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// A summon records who the palette opened over and nothing they hold: no copy, no accessibility read, no clipboard change.
func TestASummonRecordsTheSourceIdentityAndNoText(t *testing.T) {
	set := fake.NewSet()
	editor := platform.SelectionSource{AppName: "Editor", AppID: "editor", PID: 7, Window: "41", Control: "field"}
	set.SelectionSources.SetCurrent(editor)
	set.SelectedText.Select("private words")
	set.SelectedText.SelectAccessible("private words")
	if err := set.Clipboard.WriteText("keep me"); err != nil {
		t.Fatal(err)
	}
	p := &App{ports: set.Ports()}

	p.recordSelectionSourceOnSummon()
	source, known := p.summonSource.load()

	if !known || source != editor {
		t.Fatalf("recorded %+v, %v; want the editor", source, known)
	}
	if len(set.SelectedText.Requests()) != 0 || set.SelectedText.AccessibleReads() != 0 {
		t.Fatalf("the summon read the selection: copies %v, accessibility reads %d", set.SelectedText.Requests(), set.SelectedText.AccessibleReads())
	}
	if clip, _ := set.Clipboard.ReadText(); clip != "keep me" {
		t.Fatalf("the summon changed the clipboard to %q", clip)
	}
}

// A summon whose source cannot be named records none, so the AI's read fails before it asks.
func TestASummonWithoutANameableSourceRecordsNone(t *testing.T) {
	set := fake.NewSet()
	set.SelectionSources.Fail(platform.ErrUnsupported)
	p := &App{ports: set.Ports()}
	p.recordSelectionSourceOnSummon()
	if _, known := p.summonSource.load(); known {
		t.Fatal("an unnamed source was recorded")
	}
	if source, known := p.aiSelection().Source(); known {
		t.Fatalf("the AI sees a source %+v", source)
	}
}
