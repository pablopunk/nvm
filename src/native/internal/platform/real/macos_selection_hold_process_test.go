package real

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// shellHold starts a shell script in place of the macOS helper, so the real pipes and reaping run on any Unix.
func shellHold(t *testing.T, script string) macSelectionSources {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the hold helper runs on Unix only")
	}
	return macSelectionSources{ownPID: 1, start: func(string, []string) (holdPipes, error) {
		return startHoldProcess("/bin/sh", []string{"-c", script})
	}}
}

const shellTextEditHeld = `printf '%s\n' '{"pid":412,"launched":"1","bundle":"com.apple.TextEdit","name":"TextEdit","window":""}'; `

func TestAHelperThatExitsWithStatusTwoMidReadIsDenied(t *testing.T) {
	sources := shellHold(t, shellTextEditHeld+`read line; exit 2`)
	held, err := sources.HoldFocused(context.Background(), textEditInFront)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := held.ReadSelectedText(context.Background()); !errors.Is(err, platform.ErrDenied) {
		t.Fatalf("read = %v; want ErrDenied", err)
	}
	if _, err := held.ReadSelectedText(context.Background()); !errors.Is(err, platform.ErrTargetGone) {
		t.Fatalf("read after the helper exited = %v; want ErrTargetGone", err)
	}
}

func TestACrashedHelperIsReapedAndItsHoldIsGone(t *testing.T) {
	sources := shellHold(t, shellTextEditHeld+`read line; kill -9 $$`)
	held, err := sources.HoldFocused(context.Background(), textEditInFront)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := held.ReadSelectedText(context.Background()); !errors.Is(err, platform.ErrTargetGone) {
		t.Fatalf("read = %v; want ErrTargetGone", err)
	}
	reaped := held.(*macHeldSelection).pipes.stop()
	if reaped != -1 {
		t.Fatalf("exit status = %d; want -1 for a killed helper", reaped)
	}
}

func TestAHelperThatIgnoresTheEndOfItsCommandsIsKilledAndReaped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hold helper runs on Unix only")
	}
	pipes, err := startHoldProcess("/bin/sh", []string{"-c", `exec sleep 30`})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if status := pipes.stop(); status != -1 {
		t.Fatalf("exit status = %d; want -1 for a killed helper", status)
	}
	if waited := time.Since(started); waited > holdStopGrace+time.Second {
		t.Fatalf("stop took %v", waited)
	}
	if status := pipes.stop(); status != -1 {
		t.Fatalf("a second stop = %d", status)
	}
}

func TestAHelperThatRefusesAtTheStartIsReapedWithItsStatus(t *testing.T) {
	sources := shellHold(t, `exit 4`)
	if held, err := sources.HoldFocused(context.Background(), textEditInFront); held != nil || !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("held %v, err %v; want ErrConflict", held, err)
	}
}
