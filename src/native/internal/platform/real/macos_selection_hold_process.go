package real

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// holdStopGrace is how long a hold may take to exit after its commands pipe closes before it is killed.
const holdStopGrace = 500 * time.Millisecond

// heldProcess is one running hold helper. A single waiter reaps it as soon as it exits and keeps its exit status;
// stop only signals the helper and waits for that waiter, so no exit goes unreaped.
type heldProcess struct {
	cmd      *exec.Cmd
	commands io.Closer
	replies  io.Closer
	exited   chan struct{}
	exitCode int
	stopOnce sync.Once
}

// startHoldProcess runs the helper with its own pipes for commands and replies. The parent keeps one end of each, so
// reaping the helper never closes a pipe a read is still using: a read sees the end of the replies once it exits.
func startHoldProcess(binary string, args []string) (holdPipes, error) {
	commandsRead, commandsWrite, err := os.Pipe()
	if err != nil {
		return holdPipes{}, err
	}
	repliesRead, repliesWrite, err := os.Pipe()
	if err != nil {
		closeAll(commandsRead, commandsWrite)
		return holdPipes{}, err
	}
	cmd := exec.Command(binary, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = commandsRead, repliesWrite, io.Discard
	if err := cmd.Start(); err != nil {
		closeAll(commandsRead, commandsWrite, repliesRead, repliesWrite)
		return holdPipes{}, err
	}
	closeAll(commandsRead, repliesWrite)
	process := &heldProcess{cmd: cmd, commands: commandsWrite, replies: repliesRead, exited: make(chan struct{})}
	go process.reapOnExit()
	return holdPipes{commands: commandsWrite, replies: bufio.NewReader(repliesRead), stop: process.stop}, nil
}

func closeAll(files ...*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}

// reapOnExit is the one waiter: it reaps the helper the moment it exits, by itself or after stop, and keeps its status.
func (p *heldProcess) reapOnExit() {
	_ = p.cmd.Wait()
	p.exitCode = p.cmd.ProcessState.ExitCode()
	close(p.exited)
}

func (p *heldProcess) stop() int {
	p.stopOnce.Do(func() {
		_ = p.commands.Close()
		select {
		case <-p.exited:
		case <-time.After(holdStopGrace):
			_ = p.cmd.Process.Kill()
			<-p.exited
		}
		_ = p.replies.Close()
	})
	<-p.exited
	return p.exitCode
}
