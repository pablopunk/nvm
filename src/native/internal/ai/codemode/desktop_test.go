package codemode

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
)

const quitMusic = `result, err := ctx.Desktop().Apps().Quit("` + musicPath + `")
return result, err`

const forceQuitMusic = `result, err := ctx.Desktop().Apps().ForceQuit("` + musicPath + `")
return result, err`

func TestQuitRunsWithoutAskingAndNamesTheIndexedApp(t *testing.T) {
	f := newDesktopFixture(t)
	result := f.run(quitMusic)
	if result.Failed {
		t.Fatalf("result = %+v", result)
	}
	if quit, _, forced := f.apps.effects(); !slices.Equal(quit, []string{musicPath}) || forced != 0 {
		t.Fatalf("quit %v, forced %d", quit, forced)
	}
	rows := f.steps.snapshot()
	if len(rows) != 1 || rows[0].asked || !strings.Contains(rows[0].detail, "Quit Music") {
		t.Fatalf("rows = %+v", rows)
	}
	contains(t, result.Text, "quit Music")
}

func TestHideRunsWithoutAsking(t *testing.T) {
	f := newDesktopFixture(t)
	if result := f.run(`return nil, ctx.Desktop().Apps().Hide("` + safariPath + `")`); result.Failed {
		t.Fatalf("result = %+v", result)
	}
	if _, hidden, _ := f.apps.effects(); !slices.Equal(hidden, []string{safariPath}) {
		t.Fatalf("hidden %v", hidden)
	}
	if rows := f.steps.snapshot(); len(rows) != 1 || rows[0].asked {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestAnAppTheIndexDoesNotListIsRefusedUnasked(t *testing.T) {
	f := newDesktopFixture(t)
	result := f.run(`result, err := ctx.Desktop().Apps().Quit("/usr/bin/ssh-agent")
return result, err`)
	if !result.Failed {
		t.Fatalf("result = %+v", result)
	}
	if quit, _, _ := f.apps.effects(); len(quit) != 0 {
		t.Fatalf("quit %v", quit)
	}
}

func TestForceQuitAsksWithEveryProcessAndEndsThem(t *testing.T) {
	f := newDesktopFixture(t)
	f.steps.decide = allow
	result := f.runTyped(forceQuitMusic)
	if result.Failed {
		t.Fatalf("result = %+v", result)
	}
	rows := f.steps.snapshot()
	if len(rows) != 1 || !rows[0].asked {
		t.Fatalf("rows = %+v", rows)
	}
	contains(t, rows[0].detail, "Force quit Music", "2 processes", "Unsaved changes", "Process 401:", "Process 402:")
	if _, _, forced := f.apps.effects(); forced != 1 {
		t.Fatalf("force quit %d times", forced)
	}
	contains(t, result.Text, "force quit Music (the user allowed it)")
}

func TestADeclinedForceQuitEndsNothing(t *testing.T) {
	f := newDesktopFixture(t)
	f.steps.decide = decline
	if result := f.runTyped(forceQuitMusic); !result.Failed {
		t.Fatalf("result = %+v", result)
	}
	if _, _, forced := f.apps.effects(); forced != 0 {
		t.Fatalf("force quit %d times", forced)
	}
}

// A process that starts after the user was asked is not among those the user allowed, so nothing is ended.
func TestForceQuitRefusesProcessesTheUserDidNotSee(t *testing.T) {
	f := newDesktopFixture(t)
	f.steps.decide = func(*fakeRow, context.Context) (bool, error) {
		f.apps.startProcess(musicPath, 403)
		return true, nil
	}
	if result := f.runTyped(forceQuitMusic); !result.Failed {
		t.Fatalf("result = %+v", result)
	}
	if _, _, forced := f.apps.effects(); forced != 0 {
		t.Fatalf("force quit %d times", forced)
	}
}

// An app that is not running asks nothing and ends nothing, and stays so when it starts during the call.
func TestForceQuitOfAnAppThatIsNotRunningAsksNothing(t *testing.T) {
	f := newDesktopFixture(t)
	f.apps.onInstances = func(reads int) {
		if reads == 2 {
			f.apps.startProcess(safariPath, 501)
		}
	}
	result := f.runTyped(`result, err := ctx.Desktop().Apps().ForceQuit("` + safariPath + `")
return result, err`)
	if rows := f.steps.snapshot(); len(rows) != 1 || rows[0].asked {
		t.Fatalf("rows = %+v", rows)
	}
	if !result.Failed {
		t.Fatalf("an app that started during the call was force quit unasked: %+v", result)
	}
	if _, _, forced := f.apps.effects(); forced != 0 {
		t.Fatalf("force quit %d times", forced)
	}
}

// A turn nobody typed cannot answer, so the host's policy refuses force quit there.
func TestForceQuitIsRefusedInABackgroundTurn(t *testing.T) {
	f := newDesktopFixture(t)
	f.steps.decide = allow
	if result := f.run(forceQuitMusic); !result.Failed {
		t.Fatalf("result = %+v", result)
	}
	if _, _, forced := f.apps.effects(); forced != 0 {
		t.Fatalf("force quit %d times", forced)
	}
}

func TestQuittingEveryAppAndLaunchingAreNotForPrograms(t *testing.T) {
	f := newDesktopFixture(t)
	f.steps.decide = allow
	for _, body := range []string{`return ctx.Desktop().Apps().QuitAll()`, `return nil, ctx.Desktop().Apps().Launch("` + safariPath + `")`} {
		if result := f.runTyped(body); !result.Failed || !strings.Contains(result.Text, "not available to programs") {
			t.Fatalf("result = %+v", result)
		}
	}
}

func TestReadingWindowTitlesAsksAndMakesTheTurnPrivate(t *testing.T) {
	f := newDesktopFixture(t)
	f.steps.decide = allow
	private := &agent.PrivateData{}
	result := f.runIn(agent.WithPrivateData(context.Background(), private), leftHalfExample)
	if result.Failed || !result.Private || !private.WasRead() {
		t.Fatalf("result = %+v", result)
	}
	if placed := f.windows.placedHandles(); !slices.Equal(placed, []api.WindowHandle{"w-safari"}) {
		t.Fatalf("placed %v", placed)
	}
	rows := f.steps.snapshot()
	if len(rows) != 2 || !rows[0].asked || rows[1].asked {
		t.Fatalf("rows = %+v", rows)
	}
	contains(t, rows[0].detail, "Read the titles of open windows of apps named “Safari”")
}

func TestADeclinedWindowListingReadsNoTitle(t *testing.T) {
	f := newDesktopFixture(t)
	f.steps.decide = decline
	result := f.run(`windows, err := ctx.Desktop().WindowManagement().Windows(api.WindowQuery{})
return len(windows), err`)
	if !result.Failed || strings.Contains(result.Text, "Bank statement") || result.Private {
		t.Fatalf("result = %+v", result)
	}
}

func TestArrangingTheFrontWindowRunsWithoutAsking(t *testing.T) {
	f := newDesktopFixture(t)
	result := f.run(`result, err := ctx.Desktop().WindowManagement().Apply(api.WindowLayout{Kind: api.LayoutCenter}, api.WindowManagementOptions{})
return result, err`)
	if result.Failed || result.Private {
		t.Fatalf("result = %+v", result)
	}
	if rows := f.steps.snapshot(); len(rows) != 1 || rows[0].asked || rows[0].detail != "Layout: center" {
		t.Fatalf("rows = %+v", rows)
	}
}

// The index shows the app and window methods the gate allows, Hide under its api name, and none of the others.
func TestTheIndexShowsOnlyTheAppAndWindowAPIAProgramCanUse(t *testing.T) {
	apps := indexOf(t, appsAccessor)
	contains(t, apps, "read: Frontmost, List, Running, Search", "write: Hide, Quit", "destructive: ForceQuit",
		"- Quit(path string) (QuitResult, error)", "- Hide(path string) error", "- ForceQuit(path string) (QuitResult, error)")
	for _, refused := range []string{"QuitAll", "- Launch(", "ForceQuittable", "Uninstall", "- Icon(", "HideApp"} {
		if strings.Contains(apps, refused) {
			t.Errorf("the apps index shows %q, which a program cannot use", refused)
		}
	}
	windows := indexOf(t, windowsAccessor)
	contains(t, windows, "sensitive-read: Windows", "write: Apply, ApplyTo, Focus, FocusNeighbor, SwitchDesktop", "### WindowLayout")
	if strings.Contains(windows, "WaitForWindow") {
		t.Error("the windows index shows WaitForWindow, whose polling would spend a program's calls")
	}
}

// A process that restarted under the same ID and program while the user was asked reads the same in the question, but
// it is another process: the answer binds the host's identity of each process, start time included, so nothing ends.
func TestForceQuitRefusesAProcessWhoseStartTimeChanged(t *testing.T) {
	f := newDesktopFixture(t)
	f.steps.decide = func(*fakeRow, context.Context) (bool, error) {
		f.apps.restartProcess(musicPath, 401, "1b")
		return true, nil
	}
	if result := f.runTyped(forceQuitMusic); !result.Failed {
		t.Fatalf("result = %+v", result)
	}
	if _, _, forced := f.apps.effects(); forced != 0 {
		t.Fatalf("force quit %d times", forced)
	}
}

// The journal tells a force quit that ended every process from one that ended some, and from one that ended none
// because the processes had gone on their own.
func TestTheForceQuitJournalSaysWhatTheHelperEnded(t *testing.T) {
	for _, c := range []struct {
		outcome appfeature.QuitOutcome
		says    string
	}{
		{appfeature.QuitOutcome{Found: 2, Killed: 2}, "force quit Music (the user allowed it)"},
		{appfeature.QuitOutcome{Found: 2, Killed: 1}, "force quit some of Music's processes"},
		{appfeature.QuitOutcome{Found: 2}, "force quit nothing: Music's processes had already ended"},
	} {
		f := newDesktopFixture(t)
		f.steps.decide = allow
		outcome := c.outcome
		f.apps.forceOutcome = &outcome
		result := f.runTyped(forceQuitMusic)
		if result.Failed {
			t.Fatalf("result = %+v", result)
		}
		contains(t, result.Text, c.says)
	}
}

func TestFrontmostAndRunningAppsRunWithoutAsking(t *testing.T) {
	f := newDesktopFixture(t)
	result := f.run(`front, err := ctx.Desktop().Apps().Frontmost()
if err != nil { return nil, err }
running, err := ctx.Desktop().Apps().Running([]string{"` + musicPath + `", "` + safariPath + `"})
return []any{front.Name, running}, err`)
	if result.Failed {
		t.Fatalf("result = %+v", result)
	}
	contains(t, result.Text, `"Safari"`, `["`+musicPath+`"]`)
	for _, row := range f.steps.snapshot() {
		if row.asked {
			t.Fatalf("a read asked: %+v", row)
		}
	}
}

func TestFocusingANeighborAndSwitchingDesktopRunWithoutAsking(t *testing.T) {
	f := newDesktopFixture(t)
	result := f.run(`focused, err := ctx.Desktop().WindowManagement().FocusNeighbor("right", false)
if err != nil { return nil, err }
switched, err := ctx.Desktop().WindowManagement().SwitchDesktop("next")
return []any{focused, switched}, err`)
	if result.Failed || result.Private {
		t.Fatalf("result = %+v", result)
	}
	contains(t, result.Text, `Result: [{"ok":true},{"ok":true}]`)
	if neighbors := f.windows.focusedNeighbors(); !slices.Equal(neighbors, []string{"right"}) {
		t.Fatalf("focused %v", neighbors)
	}
	if directions := f.desktops.directions(); !slices.Equal(directions, []string{"next"}) {
		t.Fatalf("switched %v", directions)
	}
	rows := f.steps.snapshot()
	if len(rows) != 2 || rows[0].asked || rows[1].asked || rows[0].detail != "Focus the window to the right" ||
		rows[1].detail != "Switch to the next desktop" {
		t.Fatalf("rows = %+v", rows)
	}
}
