package app

import (
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/screentext"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

var summonedTerminal = platform.ScreenWindow{AppName: "Terminal", AppID: "terminal", PID: 9, Launch: 1700, Number: 12, Title: "build"}

var terminalInFront = platform.WindowApp{PID: 9, BundleID: "terminal"}

// A summon samples the exact window the palette opened over and captures nothing of it.
func TestASummonRecordsTheWindowAndCapturesNothing(t *testing.T) {
	set := fake.NewSet()
	set.ScreenWindows.Show(summonedTerminal)
	p := &App{ports: set.Ports()}

	p.beginScreenSummon(terminalInFront)
	summon, err := p.aiScreen().Current()

	if err != nil || summon.Window != summonedTerminal {
		t.Fatalf("recorded %+v, %v; want the terminal's window", summon, err)
	}
	if apps := set.ScreenWindows.Apps(); len(apps) != 1 || apps[0] != terminalInFront {
		t.Fatalf("sampled %+v; want the app in front", apps)
	}
	if len(set.ScreenWindows.Captures()) != 0 || len(set.Text.Calls()) != 0 || len(set.Capture.Captures()) != 0 {
		t.Fatal("the summon captured the screen")
	}
	if !p.conversationOffers().ScreenRead {
		t.Fatal("the screen read is not offered where it is supported")
	}
}

// The palette's hide ends the summon: the AI sees no window.
func TestTheEndOfASummonForgetsTheWindow(t *testing.T) {
	set := fake.NewSet()
	set.ScreenWindows.Show(summonedTerminal)
	p := &App{ports: set.Ports()}
	p.beginScreenSummon(terminalInFront)
	if _, err := p.aiScreen().Current(); err != nil {
		t.Fatal(err)
	}
	p.endSummon()
	if _, err := p.aiScreen().Current(); !errors.Is(err, screentext.ErrNoRecordedWindow) {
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
		set.ScreenWindows.Show(summonedTerminal)
		p := &App{ports: set.Ports()}
		p.beginScreenSummon(terminalInFront)
		if p.aiScreen() != nil || p.conversationOffers().ScreenRead || len(set.ScreenWindows.Apps()) != 0 {
			t.Fatalf("without %s the screen read is offered or a window recorded", missing)
		}
	}
}
