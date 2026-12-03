package real

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func TestMacAppProcessesKeepOnlyCompleteInstances(t *testing.T) {
	h := fake.NewHelper()
	h.Script("helper", fake.HelperScript{Stdout: []byte(`[{"pid":101,"executable":"/Applications/Notes.app/Contents/MacOS/Notes","started":"1764756000000"},{"pid":102,"executable":"","started":"1"}]`)})
	got, err := macAppProcesses{macHelper{helper: h, binary: "helper"}}.Instances(context.Background(), platform.AppTarget{Path: "/Applications/Notes.app"})
	want := []platform.AppProcess{{PID: 101, Executable: "/Applications/Notes.app/Contents/MacOS/Notes", Started: "1764756000000"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Instances = %+v, %v; want %+v", got, err, want)
	}
	if args := h.Calls()[0].Args; !slices.Equal(args, []string{"apps", "instances", "/Applications/Notes.app"}) {
		t.Fatalf("args = %v", args)
	}
}

// TestMacForceQuitHandsTheWholeIdentityToTheHelper: the helper matches the instance itself; nothing signals a number.
func TestMacForceQuitHandsTheWholeIdentityToTheHelper(t *testing.T) {
	h := fake.NewHelper()
	h.Script("helper", fake.HelperScript{}, fake.HelperScript{ExitCode: helperProcessGone})
	m := macAppProcesses{macHelper{helper: h, binary: "helper"}}
	process := platform.AppProcess{PID: 101, Executable: "/Applications/Notes.app/Contents/MacOS/Notes", Started: "1764756000000"}
	if err := m.ForceQuit(context.Background(), process); err != nil {
		t.Fatalf("ForceQuit = %v", err)
	}
	if args := h.Calls()[0].Args; !slices.Equal(args, []string{"apps", "force-quit", "101", process.Executable, process.Started}) {
		t.Fatalf("args = %v", args)
	}
	if err := m.ForceQuit(context.Background(), process); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("ForceQuit of a changed instance = %v; want ErrNotFound", err)
	}
	if err := m.ForceQuit(context.Background(), platform.AppProcess{PID: 101}); !errors.Is(err, platform.ErrNotFound) || len(h.Calls()) != 2 {
		t.Fatalf("an incomplete identity reached the helper: %v", err)
	}
}

// TestMacAppProcessesNeverOfferOrEndNevermindItself: the host's own PID is left out of the list and refused at once.
func TestMacAppProcessesNeverOfferOrEndNevermindItself(t *testing.T) {
	self := os.Getpid()
	list := []byte(`[{"pid":` + strconv.Itoa(self) + `,"executable":"/Applications/Nevermind.app/Contents/MacOS/Nevermind","started":"1"},` +
		`{"pid":101,"executable":"/Applications/Notes.app/Contents/MacOS/Notes","started":"2"}]`)
	got, err := parseMacAppProcesses(list, self)
	if err != nil || len(got) != 1 || got[0].PID != 101 {
		t.Fatalf("parsed %+v, %v; want only Notes", got, err)
	}
	h := fake.NewHelper()
	m := macAppProcesses{macHelper{helper: h, binary: "helper"}}
	if err := m.ForceQuit(context.Background(), platform.AppProcess{PID: self, Executable: "/x", Started: "1"}); !errors.Is(err, platform.ErrNotFound) || len(h.Calls()) != 0 {
		t.Fatalf("ForceQuit of Nevermind = %v after %d helper calls; want a refusal before the helper", err, len(h.Calls()))
	}
}
