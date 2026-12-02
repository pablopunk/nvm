//go:build darwin

package real

import (
	"bufio"
	"io"
	"os/exec"
	"sync"
	"time"
)

// holdStopGrace is how long a hold may take to exit after its commands pipe closes before it is killed.
const holdStopGrace = 500 * time.Millisecond

// startHoldProcess runs the helper with pipes for commands and replies. Closing the commands pipe lets a running hold
// exit on its own; one that does not within holdStopGrace is killed.
func startHoldProcess(binary string, args []string) (holdPipes, error) {
	cmd := exec.Command(binary, args...)
	cmd.Stderr = io.Discard
	commands, err := cmd.StdinPipe()
	if err != nil {
		return holdPipes{}, err
	}
	replies, err := cmd.StdoutPipe()
	if err != nil {
		return holdPipes{}, err
	}
	if err := cmd.Start(); err != nil {
		return holdPipes{}, err
	}
	return holdPipes{commands: commands, replies: bufio.NewReader(replies), stop: stopOnce(cmd, commands)}, nil
}

func stopOnce(cmd *exec.Cmd, commands io.Closer) func() int {
	var once sync.Once
	exitCode := -1
	return func() int {
		once.Do(func() {
			_ = commands.Close()
			exited := make(chan struct{})
			go func() {
				_ = cmd.Wait()
				close(exited)
			}()
			select {
			case <-exited:
			case <-time.After(holdStopGrace):
				_ = cmd.Process.Kill()
				<-exited
			}
			exitCode = cmd.ProcessState.ExitCode()
		})
		return exitCode
	}
}
