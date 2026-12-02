package real

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const testHelperBinary = "/unused/macos-selected-text"

// scriptedSelection scripts lsappinfo for a frontmost Slack (pid 777), then the helper's own answer.
func scriptedSelection(t *testing.T, pid int, answer fake.HelperScript) *fake.Helper {
	withoutInProcessFrontmost(t)
	helper := fake.NewHelper()
	helper.Script(lsappinfoPath,
		fake.HelperScript{Stdout: []byte("ASN:0x0-0x1234:")},
		fake.HelperScript{Stdout: []byte(`"CFBundleIdentifier"="com.tinyspeck.slackmacgap"` + "\n" + `"pid"=` + strconv.Itoa(pid))},
	)
	helper.Script(testHelperBinary, answer)
	return helper
}

func TestAccessibleSelectionReadsTheFrontmostAppThroughTheHelper(t *testing.T) {
	helper := scriptedSelection(t, 777, fake.HelperScript{Stdout: []byte("hello")})
	got, err := macAccessibleSelection(context.Background(), helper, testHelperBinary)
	if err != nil || got != "hello" {
		t.Fatalf("macAccessibleSelection = %q, %v", got, err)
	}
	calls := helper.Calls()
	last := calls[len(calls)-1]
	if last.Binary != testHelperBinary || len(last.Args) != 2 || last.Args[0] != "read" || last.Args[1] != "777" {
		t.Fatalf("helper call = %+v, want `read 777`", last)
	}
}

func TestAccessibleSelectionIsEmptyWhenTheAppExposesNone(t *testing.T) {
	helper := scriptedSelection(t, 777, fake.HelperScript{ExitCode: helperExitNoSelection})
	if got, err := macAccessibleSelection(context.Background(), helper, testHelperBinary); err != nil || got != "" {
		t.Fatalf("macAccessibleSelection = %q, %v; want empty and no error", got, err)
	}
}

// TestCopySelectionAsksTheHelperNotSystemEvents: the helper posts Command+C with exactly the Command flag after the
// shortcut's modifiers are up; an osascript keystroke would inherit the held Control and Alt.
func TestCopySelectionAsksTheHelperNotSystemEvents(t *testing.T) {
	helper := scriptedSelection(t, 777, fake.HelperScript{})
	if err := macCopySelection(context.Background(), helper, testHelperBinary); err != nil {
		t.Fatalf("macCopySelection: %v", err)
	}
	for _, call := range helper.Calls() {
		if call.Binary == "osascript" {
			t.Fatalf("copy used osascript: %+v", call)
		}
	}
	calls := helper.Calls()
	last := calls[len(calls)-1]
	if last.Binary != testHelperBinary || last.Args[0] != "copy" || last.Args[1] != "777" {
		t.Fatalf("helper call = %+v, want `copy 777`", last)
	}
}

func TestSelectionHelperExitCodesBecomePortErrors(t *testing.T) {
	tests := map[int]error{
		helperExitDenied:        platform.ErrDenied,
		helperExitNotFrontmost:  platform.ErrConflict,
		helperExitModifiersHeld: platform.ErrConflict,
		helperExitProtected:     platform.ErrProtectedTarget,
	}
	for code, want := range tests {
		helper := scriptedSelection(t, 777, fake.HelperScript{ExitCode: code})
		if err := macCopySelection(context.Background(), helper, testHelperBinary); !errors.Is(err, want) {
			t.Errorf("exit %d: error = %v, want %v", code, err, want)
		}
	}
	helper := scriptedSelection(t, 777, fake.HelperScript{ExitCode: 1})
	if err := macCopySelection(context.Background(), helper, testHelperBinary); err == nil {
		t.Error("exit 1: want an error")
	}
}

func TestSelectionNeverTargetsNevermindItself(t *testing.T) {
	helper := scriptedSelection(t, os.Getpid(), fake.HelperScript{})
	if err := macCopySelection(context.Background(), helper, testHelperBinary); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
	for _, call := range helper.Calls() {
		if call.Binary == testHelperBinary {
			t.Fatalf("helper ran against Nevermind: %+v", call)
		}
	}
}

// Finding 1: the guarded operations carry the approved app and window to the helper, which checks both immediately
// before it acts; the app in front is never looked up again in Go.
func TestGuardedSelectionCarriesTheApprovedAppAndWindowToTheHelper(t *testing.T) {
	target := platform.SelectionTarget{PID: 777, Window: "777:42"}
	helper := fake.NewHelper()
	helper.Script(testHelperBinary, fake.HelperScript{Stdout: []byte("hello")}, fake.HelperScript{})
	if got, err := macGuardedAccessibleSelection(context.Background(), helper, testHelperBinary, target); err != nil || got != "hello" {
		t.Fatalf("macGuardedAccessibleSelection = %q, %v", got, err)
	}
	if err := macGuardedCopySelection(context.Background(), helper, testHelperBinary, target); err != nil {
		t.Fatalf("macGuardedCopySelection: %v", err)
	}
	calls := helper.Calls()
	if len(calls) != 2 {
		t.Fatalf("helper calls = %+v; want the read and the copy alone", calls)
	}
	for i, operation := range []string{"read-guarded", "copy-guarded"} {
		if args := calls[i].Args; len(args) != 3 || args[0] != operation || args[1] != "777" || args[2] != "777:42" {
			t.Fatalf("call %d = %+v; want `%s 777 777:42`", i, calls[i], operation)
		}
	}
}

// Findings 1 and 3: a changed window and a focus that cannot be checked are refusals, as is a target with no window.
func TestGuardedSelectionHelperRefusalsBecomePortErrors(t *testing.T) {
	target := platform.SelectionTarget{PID: 777, Window: "777:42"}
	tests := map[int]error{
		helperExitWindowChanged: platform.ErrConflict,
		helperExitUnverified:    platform.ErrUnverifiedTarget,
		helperExitProtected:     platform.ErrProtectedTarget,
		helperExitNotFrontmost:  platform.ErrConflict,
	}
	for code, want := range tests {
		helper := fake.NewHelper()
		helper.Script(testHelperBinary, fake.HelperScript{ExitCode: code})
		if err := macGuardedCopySelection(context.Background(), helper, testHelperBinary, target); !errors.Is(err, want) {
			t.Errorf("exit %d: error = %v, want %v", code, err, want)
		}
	}
	for _, unnamed := range []platform.SelectionTarget{{PID: 777}, {Window: "777:42"}, {PID: os.Getpid(), Window: "1:1"}} {
		helper := fake.NewHelper()
		if err := macGuardedCopySelection(context.Background(), helper, testHelperBinary, unnamed); !errors.Is(err, platform.ErrUnverifiedTarget) || len(helper.Calls()) != 0 {
			t.Errorf("target %+v: error = %v, calls %v; want ErrUnverifiedTarget and no helper call", unnamed, err, helper.Calls())
		}
	}
}
