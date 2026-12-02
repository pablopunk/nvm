package real

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

const textEditHeld = `{"pid":412,"launched":"1733130000.5","bundle":"com.apple.TextEdit","name":"TextEdit","window":"Notes.rtf"}` + "\n"

// scriptedHold plays the helper: it writes first, then answers each command with the next reply, and records commands.
type scriptedHold struct {
	mu       sync.Mutex
	commands []string
	stopped  bool
	exitCode int
}

// textEditInFront is the app the summon found in front, the one textEditHeld names.
var textEditInFront = platform.WindowApp{PID: 412, BundleID: "com.apple.TextEdit"}

func (s *scriptedHold) starter(first string, replies ...string) func(string, []string) (holdPipes, error) {
	return func(_ string, args []string) (holdPipes, error) {
		if len(args) != 3 || args[0] != selectionHoldSubcommand || args[1] != "412" || args[2] != "com.apple.TextEdit" {
			return holdPipes{}, fmt.Errorf("unexpected args %v", args)
		}
		commandsReader, commandsWriter := io.Pipe()
		repliesReader, repliesWriter := io.Pipe()
		go s.serve(commandsReader, repliesWriter, first, replies)
		stop := func() int {
			s.mu.Lock()
			s.stopped = true
			s.mu.Unlock()
			_ = commandsWriter.Close()
			_ = repliesReader.Close()
			return s.exitCode
		}
		return holdPipes{commands: commandsWriter, replies: bufio.NewReader(repliesReader), stop: stop}, nil
	}
}

func (s *scriptedHold) serve(commands io.Reader, replies io.WriteCloser, first string, script []string) {
	defer replies.Close()
	if first == "" {
		return
	}
	if _, err := io.WriteString(replies, first); err != nil {
		return
	}
	scanner := bufio.NewScanner(commands)
	for _, reply := range script {
		if !scanner.Scan() {
			return
		}
		s.mu.Lock()
		s.commands = append(s.commands, scanner.Text())
		s.mu.Unlock()
		if reply == "hang" {
			select {}
		}
		if _, err := io.WriteString(replies, reply); err != nil {
			return
		}
	}
}

func (s *scriptedHold) wasStopped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopped
}

func TestTheHoldNamesTheAppInstanceAndWindowAndReadsTheHeldElement(t *testing.T) {
	script := &scriptedHold{}
	sources := macSelectionSources{ownPID: 1, start: script.starter(textEditHeld, "text 13\nthis are fine", "none\n")}
	held, err := sources.HoldFocused(context.Background(), textEditInFront)
	if err != nil {
		t.Fatal(err)
	}
	want := platform.SelectionSource{AppName: "TextEdit", AppID: "com.apple.TextEdit", PID: 412, LaunchedAt: "1733130000.5", WindowTitle: "Notes.rtf"}
	if held.Source() != want {
		t.Fatalf("source = %+v; want %+v", held.Source(), want)
	}
	if text, err := held.ReadSelectedText(context.Background()); err != nil || text != "this are fine" {
		t.Fatalf("read = %q, %v", text, err)
	}
	if text, err := held.ReadSelectedText(context.Background()); err != nil || text != "" {
		t.Fatalf("an empty selection read = %q, %v", text, err)
	}
	held.Release()
	waitFor(t, script.wasStopped)
	if _, err := held.ReadSelectedText(context.Background()); !errors.Is(err, platform.ErrTargetGone) {
		t.Fatalf("a read after release = %v; want ErrTargetGone", err)
	}
}

func TestTheHoldRefusesAProtectedFieldAndKeepsHolding(t *testing.T) {
	script := &scriptedHold{}
	sources := macSelectionSources{ownPID: 1, start: script.starter(textEditHeld, "protected\n", "gone\n")}
	held, err := sources.HoldFocused(context.Background(), textEditInFront)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := held.ReadSelectedText(context.Background()); !errors.Is(err, platform.ErrProtectedTarget) {
		t.Fatalf("read = %v; want ErrProtectedTarget", err)
	}
	if _, err := held.ReadSelectedText(context.Background()); !errors.Is(err, platform.ErrTargetGone) {
		t.Fatalf("read = %v; want ErrTargetGone", err)
	}
}

func TestAHoldThatEndsBeforeNamingItsTargetFailsClosed(t *testing.T) {
	for code, want := range map[int]error{
		helperExitDenied:       platform.ErrDenied,
		helperExitNoSelection:  platform.ErrNotFound,
		helperExitNotFrontmost: platform.ErrConflict,
		helperExitProtected:    platform.ErrProtectedTarget,
	} {
		script := &scriptedHold{exitCode: code}
		held, err := macSelectionSources{ownPID: 1, start: script.starter("")}.HoldFocused(context.Background(), textEditInFront)
		if held != nil || !errors.Is(err, want) {
			t.Errorf("exit %d: held %v, err %v; want %v", code, held, err, want)
		}
	}
}

func TestTheHoldNeverHoldsAnUnnamedInstance(t *testing.T) {
	for name, first := range map[string]string{
		"no launch":   `{"pid":412,"bundle":"com.apple.TextEdit"}` + "\n",
		"not a reply": "hello\n",
	} {
		script := &scriptedHold{}
		held, err := macSelectionSources{ownPID: 1, start: script.starter(first)}.HoldFocused(context.Background(), textEditInFront)
		if held != nil || err == nil || !script.wasStopped() {
			t.Errorf("%s: held %v, err %v, stopped %v", name, held, err, script.wasStopped())
		}
	}
}

func TestAReadCutOffByItsContextEndsTheHold(t *testing.T) {
	script := &scriptedHold{}
	held, err := macSelectionSources{ownPID: 1, start: script.starter(textEditHeld, "hang")}.HoldFocused(context.Background(), textEditInFront)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := held.ReadSelectedText(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("read = %v; want the deadline", err)
	}
	if _, err := held.ReadSelectedText(context.Background()); !errors.Is(err, platform.ErrTargetGone) {
		t.Fatalf("read after a cut-off read = %v; want ErrTargetGone", err)
	}
	waitFor(t, script.wasStopped)
}

func TestAHoldNamingAnotherAppThanTheOneInFrontRefuses(t *testing.T) {
	script := &scriptedHold{}
	other := `{"pid":412,"launched":"1","bundle":"com.apple.Terminal","name":"Terminal","window":""}` + "\n"
	held, err := macSelectionSources{ownPID: 1, start: script.starter(other)}.HoldFocused(context.Background(), textEditInFront)
	if held != nil || !errors.Is(err, platform.ErrConflict) || !script.wasStopped() {
		t.Fatalf("held %v, err %v, stopped %v; want ErrConflict and a stopped helper", held, err, script.wasStopped())
	}
}

func TestAHoldWithoutAnAppInFrontNeverStartsTheHelper(t *testing.T) {
	started := false
	sources := macSelectionSources{ownPID: 1, start: func(string, []string) (holdPipes, error) {
		started = true
		return holdPipes{}, errors.New("started")
	}}
	for _, front := range []platform.WindowApp{{}, {PID: 412}, {PID: 1, BundleID: "nevermind"}} {
		if held, err := sources.HoldFocused(context.Background(), front); held != nil || err == nil || started {
			t.Fatalf("%+v: held %v, err %v, started %v", front, held, err, started)
		}
	}
}

func TestReleaseDoesNotWaitForAStuckRead(t *testing.T) {
	script := &scriptedHold{}
	held, err := macSelectionSources{ownPID: 1, start: script.starter(textEditHeld, "hang")}.HoldFocused(context.Background(), textEditInFront)
	if err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() {
		_, err := held.ReadSelectedText(context.Background())
		read <- err
	}()
	waitFor(t, func() bool { return script.commandCount() == 1 })
	released := make(chan struct{})
	go func() {
		held.Release()
		close(released)
	}()
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("Release waited for the stuck read")
	}
	if err := <-read; !errors.Is(err, platform.ErrTargetGone) {
		t.Fatalf("stuck read after release = %v; want ErrTargetGone", err)
	}
}

func TestAReadPausedBeforeAdmissionNeverWritesAfterRelease(t *testing.T) {
	script := &scriptedHold{}
	sources := macSelectionSources{ownPID: 1, start: script.starter(textEditHeld, "text 5\nwords")}
	held, err := sources.HoldFocused(context.Background(), textEditInFront)
	if err != nil {
		t.Fatal(err)
	}
	hold := held.(*macHeldSelection)
	commands := &recordedCommands{}
	hold.pipes.commands = commands
	paused, resume := make(chan struct{}), make(chan struct{})
	hold.beforeReadAdmission = func() {
		close(paused)
		<-resume
	}
	read := make(chan error, 1)
	go func() {
		_, err := held.ReadSelectedText(context.Background())
		read <- err
	}()
	<-paused
	held.Release()
	close(resume)
	if err := <-read; !errors.Is(err, platform.ErrTargetGone) {
		t.Fatalf("read resumed after release = %v; want ErrTargetGone", err)
	}
	if commands.count() != 0 {
		t.Fatalf("%d commands reached the helper after release", commands.count())
	}
}

// recordedCommands stands in for the commands pipe and counts every write that reaches it.
type recordedCommands struct {
	mu     sync.Mutex
	writes int
}

func (r *recordedCommands) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.writes++
	return len(p), nil
}

func (r *recordedCommands) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.writes
}

func (s *scriptedHold) commandCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.commands)
}

func waitFor(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(time.Millisecond)
	}
}
