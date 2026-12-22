package real

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sys/cpu"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/transcribecpp"
)

// errSpeechSessionClosed is a request to a session that was closed or whose child ended.
var errSpeechSessionClosed = errors.New("the on-device speech model stopped")

// speechRecognizer runs the on-device model in a child process of the app, on the transcribe.cpp library the app
// ships (Hex's engine), or on library when it is set.
type speechRecognizer struct {
	library string
}

// NewSpeechRecognizer runs the on-device model on the transcribe.cpp library at library, for tools that run outside the
// packaged app. The binary that calls it must serve transcribecpp.Main, since the child is the same binary.
func NewSpeechRecognizer(library string) platform.SpeechRecognizer {
	return speechRecognizer{library: library}
}

// Open starts the child that loads the model file at model.
func (r speechRecognizer) Open(model string) (platform.SpeechSession, error) {
	library := r.library
	if library == "" {
		library = bundledTranscribeLibrary()
	}
	if library == "" {
		return nil, fmt.Errorf("%w: this build does not ship the speech runtime", platform.ErrUnsupported)
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return startSpeechChild(exec.Command(executable, transcribecpp.ChildFlag, library, model))
}

// speechChild is one running child. Requests go out one at a time; the replies come back in order.
type speechChild struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	replies *bufio.Reader
	stderr  *tailBuffer
	ready   chan struct{}
	// loadErr is set before ready closes when the model could not be loaded.
	loadErr error

	mu        sync.Mutex
	closeOnce sync.Once
}

func startSpeechChild(cmd *exec.Cmd) (*speechChild, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	child := &speechChild{cmd: cmd, stdin: stdin, replies: bufio.NewReader(stdout), stderr: &tailBuffer{limit: 4096, headLimit: 1024}, ready: make(chan struct{})}
	cmd.Stderr = child.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start the speech model: %w", err)
	}
	go child.awaitReady()
	return child, nil
}

// awaitReady reads the child's first reply, which says whether the model loaded.
func (c *speechChild) awaitReady() {
	defer close(c.ready)
	reply, err := c.readReply()
	switch {
	case err != nil:
		c.loadErr = err
	case reply.Error != "":
		c.loadErr = fmt.Errorf("load the speech model: %s", reply.Error)
	case !reply.Ready:
		c.loadErr = errors.New("the speech model answered before it was ready")
	}
	if c.loadErr != nil {
		_ = c.Close()
	}
}

// Transcribe sends pcm and waits for its text. A cancelled request ends the child, since a request cannot be taken
// back; the next session starts a new one.
func (c *speechChild) Transcribe(ctx context.Context, pcm []int16, language string) (string, error) {
	select {
	case <-c.ready:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if c.loadErr != nil {
		return "", c.loadErr
	}
	if len(pcm) > platform.MaxSpeechSamples {
		return "", fmt.Errorf("%w: %d samples is more than the %d one request takes", platform.ErrUnsupported, len(pcm), platform.MaxSpeechSamples)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	type answer struct {
		reply transcribecpp.Reply
		err   error
	}
	done := make(chan answer, 1)
	go func() {
		if err := transcribecpp.WriteRequest(c.stdin, pcm, language); err != nil {
			done <- answer{err: c.failure(err)}
			return
		}
		reply, err := c.readReply()
		done <- answer{reply, err}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			return "", got.err
		}
		if got.reply.Error != "" {
			return "", fmt.Errorf("transcribe on the device: %s", got.reply.Error)
		}
		return got.reply.Text, nil
	case <-ctx.Done():
		_ = c.Close()
		<-done
		return "", ctx.Err()
	}
}

func (c *speechChild) readReply() (transcribecpp.Reply, error) {
	line, err := c.replies.ReadBytes('\n')
	if err != nil {
		return transcribecpp.Reply{}, c.failure(err)
	}
	var reply transcribecpp.Reply
	if err := json.Unmarshal(line, &reply); err != nil {
		return transcribecpp.Reply{}, fmt.Errorf("the speech model answered %q: %w", strings.TrimSpace(string(line)), err)
	}
	return reply, nil
}

// failure explains a broken pipe with what the child printed before it ended.
func (c *speechChild) failure(err error) error {
	if detail := strings.TrimSpace(c.stderr.String()); detail != "" {
		return fmt.Errorf("%w: %s", errSpeechSessionClosed, detail)
	}
	return fmt.Errorf("%w: %v", errSpeechSessionClosed, err)
}

// Close ends the child, which gives the model's memory back.
func (c *speechChild) Close() error {
	c.closeOnce.Do(func() {
		_ = c.stdin.Close()
		if c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		go func() { _ = c.cmd.Wait() }()
	})
	return nil
}

// bundledTranscribeLibrary selects a fixed CPU target using the desktop's features, never the CI runner's.
func bundledTranscribeLibrary() string {
	if runtime.GOOS == "linux" {
		var optimized string
		switch {
		case runtime.GOARCH == "amd64" && cpu.X86.HasAVX2 && cpu.X86.HasFMA && cpu.X86.HasSSE42 && linuxHasF16C():
			optimized = "libtranscribe-avx2.so"
		case runtime.GOARCH == "arm64" && cpu.ARM64.HasASIMDDP:
			optimized = "libtranscribe-dotprod.so"
		}
		if optimized != "" {
			if path := existingBundledResource("lib", optimized); path != "" {
				return path
			}
		}
	}
	return existingBundledResource("lib", transcribeLibraryName(runtime.GOOS))
}

// x/sys/cpu checks AVX and OS support but does not expose F16C. Linux reports it per CPU.
func linuxHasF16C() bool {
	info, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return false
	}
	found := false
	for line := range strings.SplitSeq(string(info), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "flags" {
			continue
		}
		if !slices.Contains(strings.Fields(value), "f16c") {
			return false
		}
		found = true
	}
	return found
}

// transcribeLibraryName is the file name of the transcribe.cpp library scripts/natives/build-transcribe.sh ships.
func transcribeLibraryName(goos string) string {
	switch goos {
	case "darwin":
		return "libtranscribe.dylib"
	case "windows":
		return "transcribe.dll"
	}
	return "libtranscribe.so"
}
