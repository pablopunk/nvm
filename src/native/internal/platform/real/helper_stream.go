package real

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// maxHelperStreamLineBytes bounds one record a streaming helper prints. A longer line ends the stream.
const maxHelperStreamLineBytes = 64 << 10

// maxHelperStreamStderrBytes bounds what a streaming helper may say on stderr about why it stopped.
const maxHelperStreamStderrBytes = 4 << 10

// errHelperStreamEnded is the stop of a streaming helper that exited on its own without an error.
var errHelperStreamEnded = errors.New("the helper stream ended")

// helperLineStream runs a helper that prints one record per line until it is stopped, and calls line with each one.
type helperLineStream func(ctx context.Context, binary string, args []string, line func([]byte)) error

// streamHelperLines runs binary until ctx ends, calling line with each line it prints, in order and on one goroutine.
// Ending ctx kills the helper. Its stdin stays open while it runs, so a helper that waits for stdin to close exits
// when this process dies. It returns nil when ctx ended and otherwise why the stream stopped.
func streamHelperLines(ctx context.Context, binary string, args []string, line func([]byte)) error {
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(runCtx, binary, args...)
	cmd.WaitDelay = helperWaitDelay
	stderr := &limitedBuffer{limit: maxHelperStreamStderrBytes}
	cmd.Stderr = stderr
	stdinKeptOpenWhileRunning, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("the helper stream could not start: %w", err)
	}
	defer stdinKeptOpenWhileRunning.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("the helper stream could not start: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("the helper stream could not start: %w", err)
	}
	readErr := readHelperLines(stdout, line)
	if readErr != nil {
		stop()
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return helperStreamStop(readErr, waitErr, strings.TrimSpace(stderr.buf.String()))
}

// readHelperLines calls line with each line of r until r ends, and fails on a line longer than the bound.
func readHelperLines(r io.Reader, line func([]byte)) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 4096), maxHelperStreamLineBytes)
	for scanner.Scan() {
		if len(scanner.Bytes()) > 0 {
			line(scanner.Bytes())
		}
	}
	return scanner.Err()
}

// helperStreamStop says why a stream stopped while its caller still wanted it: an unreadable line, the helper's
// failure with what it said on stderr, or its exit on its own.
func helperStreamStop(readErr, waitErr error, stderr string) error {
	switch {
	case readErr != nil:
		return fmt.Errorf("the helper stream printed an unreadable line: %w", readErr)
	case waitErr != nil && stderr != "":
		return fmt.Errorf("the helper stream stopped: %w: %s", waitErr, stderr)
	case waitErr != nil:
		return fmt.Errorf("the helper stream stopped: %w", waitErr)
	}
	return errHelperStreamEnded
}
