package app

import (
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/screentext"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/windowmgmt"
)

var summonedTerminal = platform.ScreenWindow{AppName: "Terminal", AppID: "terminal", PID: 9, Launch: 1700, Number: 12, Title: "build"}

var terminalInFront = platform.WindowApp{PID: 9, BundleID: "terminal"}

// Showing the palette records only the app it already found in front: it starts no helper, resolves no window and
// captures nothing, so its first paint waits on nothing.
func TestShowingThePaletteRecordsTheAppAndStartsNoHelper(t *testing.T) {
	p := goldenPalette(t)
	windows := p.ports.ScreenWindows.(*fake.ScreenWindows)
	windows.Show(summonedTerminal)
	helper := p.ports.Helper.(*fake.Helper)
	ranBefore := len(helper.Calls())
	p.windowFocus.store(summonRecord{target: windowmgmt.Target{PID: terminalInFront.PID, BundleID: terminalInFront.BundleID}, known: true})

	p.onPaletteShown()

	if resolves, captures := len(windows.Resolves()), len(windows.Captures()); resolves != 0 || captures != 0 {
		t.Fatalf("the show resolved %d windows and captured %d; want none", resolves, captures)
	}
	if ran := helper.Calls()[ranBefore:]; len(ran) != 0 {
		t.Fatalf("the show ran helpers %+v; want none", ran)
	}
	summon, err := p.aiScreen().Current()
	if err != nil || summon.App.PID != terminalInFront.PID || summon.App.BundleID != terminalInFront.BundleID {
		t.Fatalf("recorded %+v, %v; want the terminal app", summon, err)
	}
	if !p.conversationOffers().ScreenRead {
		t.Fatal("the screen read is not offered where it is supported")
	}
}

// The palette's hide ends the summon: the AI sees no app.
func TestTheEndOfASummonForgetsTheApp(t *testing.T) {
	set := fake.NewSet()
	p := &App{ports: set.Ports()}
	p.beginScreenSummon(terminalInFront)
	if _, err := p.aiScreen().Current(); err != nil {
		t.Fatal(err)
	}
	p.endSummon()
	if _, err := p.aiScreen().Current(); !errors.Is(err, screentext.ErrNoRecordedApp) {
		t.Fatalf("Current after the hide = %v", err)
	}
}

// Without one-window capture, or without text recognition, nothing is recorded and read_screen is not offered.
func TestWithoutWindowCaptureOrRecognitionTheScreenIsNotOffered(t *testing.T) {
	for _, missing := range []platform.Capability{platform.CapabilityScreenWindowCapture, platform.CapabilityTextRecognize} {
		set := fake.NewSet()
		var others []platform.Capability
		for _, capability := range platform.AllCapabilities() {
			if capability != missing {
				others = append(others, capability)
			}
		}
		set.Capabilities = platform.NewCapabilities(others...)
		p := &App{ports: set.Ports()}
		p.beginScreenSummon(terminalInFront)
		if p.aiScreen() != nil || p.conversationOffers().ScreenRead || p.screenTextSummons != nil {
			t.Fatalf("without %s the screen read is offered or an app recorded", missing)
		}
	}
}
