//go:build unix

package real

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// descendantScript starts a grandchild that ignores SIGTERM and lets go of every inherited pipe, writes its pid to
// the file named by $0, and then waits on its own input like a server.
const descendantScript = `trap "" TERM
sh -c 'trap "" TERM; echo $$ > "$0.tmp"; mv "$0.tmp" "$0"; exec sleep 300' "$0" </dev/null >/dev/null 2>&1 &
echo started
cat >/dev/null`

// TestStopKillsADescendantThatIgnoresTerminateAndLeftThePipes: the program exits when its input closes, but its
// child ignores SIGTERM and holds none of the pipes, so only killing the whole group ends it.
func TestStopKillsADescendantThatIgnoresTerminateAndLeftThePipes(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	programs := testPrograms()
	identity, err := programs.Identify(context.Background(), "/bin/sh", nil)
	if err != nil {
		t.Fatal(err)
	}
	program, err := programs.Start(context.Background(), platform.LocalProgramSpec{Identity: identity, Args: []string{"-c", descendantScript, pidFile}})
	if err != nil {
		t.Fatal(err)
	}
	if line := readLine(t, bufio.NewReader(program.Stdout())); line != "started" {
		t.Fatalf("program said %q", line)
	}
	pid := waitForPidFile(t, pidFile)
	if err := program.Stop(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for processAlive(pid) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("grandchild %d survived Stop", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitForPidFile(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil {
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatal(err)
			}
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatal("the grandchild never wrote its pid")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// processAlive reports whether pid runs; a zombie waiting for its reaper counts as gone.
func processAlive(pid int) bool {
	if stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		_, rest, _ := strings.Cut(string(stat), ") ")
		return !strings.HasPrefix(rest, "Z") && !strings.HasPrefix(rest, "X")
	}
	if _, err := os.Stat("/proc/self"); err == nil {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}
