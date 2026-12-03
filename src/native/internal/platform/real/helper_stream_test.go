//go:build !windows

package real

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func collectHelperLines(ctx context.Context, script string) ([]string, error) {
	var lines []string
	err := streamHelperLines(ctx, "/bin/sh", []string{"-c", script}, func(line []byte) {
		lines = append(lines, string(line))
	})
	return lines, err
}

func TestHelperStreamReportsEachLineAndItsEnd(t *testing.T) {
	lines, err := collectHelperLines(context.Background(), `printf 'one\n\ntwo\n'`)
	if !errors.Is(err, errHelperStreamEnded) {
		t.Fatalf("err = %v, want the end of the stream", err)
	}
	if !slices.Equal(lines, []string{"one", "two"}) {
		t.Fatalf("lines = %v", lines)
	}
}

func TestHelperStreamFailureCarriesWhatTheHelperSaid(t *testing.T) {
	_, err := collectHelperLines(context.Background(), `echo 'denied: no access' >&2; exit 3`)
	if err == nil || !strings.Contains(err.Error(), "denied: no access") {
		t.Fatalf("err = %v, want the helper's stderr", err)
	}
}

func TestHelperStreamCancelKillsTheHelperAndIsNotAFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := time.Now()
	var lines []string
	err := streamHelperLines(ctx, "/bin/sh", []string{"-c", `echo ready; exec sleep 30`}, func(line []byte) {
		lines = append(lines, string(line))
		cancel()
	})
	if err != nil {
		t.Fatalf("err = %v, want nil after cancel", err)
	}
	if time.Since(started) > 10*time.Second || !slices.Equal(lines, []string{"ready"}) {
		t.Fatalf("lines %v after %v", lines, time.Since(started))
	}
}

func TestHelperStreamKeepsStdinOpenWhileItRuns(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	lines, err := collectHelperLines(ctx, `echo started; cat >/dev/null; echo stdin-closed`)
	if err != nil || !slices.Equal(lines, []string{"started"}) {
		t.Fatalf("lines %v, err %v: stdin closed before the stream was stopped", lines, err)
	}
}

func TestHelperStreamRefusesAnUnboundedLine(t *testing.T) {
	_, err := collectHelperLines(context.Background(), `head -c 70000 /dev/zero | tr '\0' a; echo; exec sleep 30`)
	if err == nil || !strings.Contains(err.Error(), "unreadable line") {
		t.Fatalf("err = %v, want the line bound", err)
	}
}
