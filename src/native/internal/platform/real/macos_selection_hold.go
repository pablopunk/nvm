package real

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// selectionHoldSubcommand starts the helper process that keeps the focused element of the frontmost app.
const selectionHoldSubcommand = "selection-hold"

// helperExitProtected is the hold's exit code for a password, secure or unclassifiable field.
const helperExitProtected = 6

// maxHeldSelectionBytes bounds one reply; the helper cuts the selection below it.
const maxHeldSelectionBytes = 1 << 20

// holdPipes are the command and reply pipes of one running hold. stop closes the commands pipe, kills a helper that
// outlives the grace, waits for the one waiter that reaps it and returns its exit status. It is safe to call more than
// once and from any goroutine.
type holdPipes struct {
	commands io.Writer
	replies  *bufio.Reader
	stop     func() int
}

// macSelectionSources holds the focused accessibility element of the frontmost app in a helper process that lives as
// long as the summon. The process keeps the AXUIElement, so a read reaches that element and never re-resolves focus.
type macSelectionSources struct {
	binary string
	ownPID int
	start  func(binary string, args []string) (holdPipes, error)
}

// heldSourceLine is the helper's first line: who it holds, never what the element holds.
type heldSourceLine struct {
	PID      int    `json:"pid"`
	Launched string `json:"launched"`
	Bundle   string `json:"bundle"`
	Name     string `json:"name"`
	Window   string `json:"window"`
}

// HoldFocused starts a hold over expected, the app the palette was summoned over, and waits for the helper to name
// what it holds. The helper refuses when another app is in front; any failure, or a named instance that is not
// expected, stops the helper.
func (m macSelectionSources) HoldFocused(ctx context.Context, expected platform.WindowApp) (platform.HeldSelection, error) {
	if expected.PID <= 0 || expected.BundleID == "" {
		return nil, fmt.Errorf("no app was in front at the summon: %w", platform.ErrNotFound)
	}
	if expected.PID == m.ownPID {
		return nil, fmt.Errorf("the app in front is Nevermind: %w", platform.ErrConflict)
	}
	pipes, err := m.start(m.binary, holdArgs(expected))
	if err != nil {
		return nil, fmt.Errorf("the selection hold could not start: %w", err)
	}
	line, err := withinContext(ctx, func() { pipes.stop() }, func() (string, error) { return pipes.replies.ReadString('\n') })
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, holdStartError(pipes.stop(), err)
	}
	source, err := parseHeldSource(line)
	if err == nil {
		err = requireExpectedInstance(source, expected)
	}
	if err != nil {
		pipes.stop()
		return nil, err
	}
	return newMacHeldSelection(source, pipes), nil
}

func holdArgs(expected platform.WindowApp) []string {
	return []string{selectionHoldSubcommand, strconv.Itoa(expected.PID), expected.BundleID}
}

// requireExpectedInstance refuses a hold whose helper named an app other than the one in front at the summon.
func requireExpectedInstance(source platform.SelectionSource, expected platform.WindowApp) error {
	if source.PID != expected.PID || source.AppID != expected.BundleID {
		return fmt.Errorf("the selection hold named %s, not the app in front at the summon: %w", source.DisplayName(), platform.ErrConflict)
	}
	return nil
}

func parseHeldSource(line string) (platform.SelectionSource, error) {
	var held heldSourceLine
	if err := json.Unmarshal([]byte(line), &held); err != nil || held.PID <= 0 || held.Launched == "" {
		return platform.SelectionSource{}, fmt.Errorf("the selection hold named no app instance")
	}
	return platform.SelectionSource{
		AppName: held.Name, AppID: held.Bundle, PID: held.PID, LaunchedAt: held.Launched, WindowTitle: held.Window,
	}, nil
}

// holdStartError maps the exit code of a hold that ended before naming its target.
func holdStartError(exitCode int, cause error) error {
	switch exitCode {
	case helperExitDenied:
		return fmt.Errorf("the selection hold was refused (Accessibility permission?): %w", platform.ErrDenied)
	case helperExitNoSelection:
		return fmt.Errorf("no focused element to hold: %w", platform.ErrNotFound)
	case helperExitNotFrontmost:
		return fmt.Errorf("another app came in front before the hold: %w", platform.ErrConflict)
	case helperExitProtected:
		return platform.ErrProtectedTarget
	}
	return fmt.Errorf("the selection hold ended with status %d: %w", exitCode, cause)
}

// macHeldSelection is one running hold. One read runs at a time; a read cut off by its context ends the hold, and
// Release never waits for a read or for the helper to exit. admission is the one gate a read command and a release
// share: a read checks released and writes its command while holding it, so once Release returns no command reaches
// the helper.
type macHeldSelection struct {
	source    platform.SelectionSource
	pipes     holdPipes
	turn      chan struct{}
	admission sync.Mutex
	released  atomic.Bool
	// beforeReadAdmission lets a test pause a read after its turn and before the admission gate; nil in production.
	beforeReadAdmission func()
}

func newMacHeldSelection(source platform.SelectionSource, pipes holdPipes) *macHeldSelection {
	return &macHeldSelection{source: source, pipes: pipes, turn: make(chan struct{}, 1)}
}

func (h *macHeldSelection) Source() platform.SelectionSource { return h.source }

// ReadSelectedText asks the helper to check the held instance and element, read the selection and check both again.
func (h *macHeldSelection) ReadSelectedText(ctx context.Context) (string, error) {
	if err := h.takeTurn(ctx); err != nil {
		return "", err
	}
	defer h.giveTurnBack()
	if h.beforeReadAdmission != nil {
		h.beforeReadAdmission()
	}
	if err := h.sendReadCommandUnlessReleased(); err != nil {
		return "", err
	}
	text, err := withinContext(ctx, h.Release, func() (string, error) { return readHeldReply(h.pipes.replies) })
	switch {
	case errors.Is(err, errHoldEnded):
		return "", h.endedHoldError()
	case err != nil && !isHoldVerdict(err):
		h.Release()
		return "", err
	case err == nil && h.released.Load():
		return "", platform.ErrTargetGone
	}
	return text, err
}

func (h *macHeldSelection) takeTurn(ctx context.Context) error {
	if h.released.Load() {
		return platform.ErrTargetGone
	}
	select {
	case h.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	if h.released.Load() {
		h.giveTurnBack()
		return platform.ErrTargetGone
	}
	return nil
}

func (h *macHeldSelection) giveTurnBack() { <-h.turn }

var errReadCommandUnsent = errors.New("the read command could not be sent")

// sendReadCommandUnlessReleased writes one read command, unless Release closed admission first.
func (h *macHeldSelection) sendReadCommandUnlessReleased() error {
	err := h.writeReadCommandWhileAdmitted()
	if errors.Is(err, errReadCommandUnsent) {
		return h.endedHoldError()
	}
	return err
}

func (h *macHeldSelection) writeReadCommandWhileAdmitted() error {
	h.admission.Lock()
	defer h.admission.Unlock()
	if h.released.Load() {
		return platform.ErrTargetGone
	}
	if _, err := io.WriteString(h.pipes.commands, "read\n"); err != nil {
		return errReadCommandUnsent
	}
	return nil
}

// endedHoldError reaps a helper that stopped answering and names why: status 2 is a refused Accessibility access.
func (h *macHeldSelection) endedHoldError() error {
	h.released.Store(true)
	if h.pipes.stop() == helperExitDenied {
		return fmt.Errorf("the selection hold was refused (Accessibility permission?): %w", platform.ErrDenied)
	}
	return platform.ErrTargetGone
}

// errHoldEnded is a reply pipe that closed: the helper exited or was stopped.
var errHoldEnded = errors.New("the selection hold ended")

// readHeldReply reads one reply: "text <bytes>" and the bytes, or one word for an outcome without text.
func readHeldReply(replies *bufio.Reader) (string, error) {
	line, err := replies.ReadString('\n')
	if err != nil {
		return "", errHoldEnded
	}
	status, size, _ := strings.Cut(strings.TrimSpace(line), " ")
	switch status {
	case "none":
		return "", nil
	case "protected":
		return "", platform.ErrProtectedTarget
	case "gone":
		return "", platform.ErrTargetGone
	case "denied":
		return "", platform.ErrDenied
	case "text":
		return readHeldText(replies, size)
	}
	return "", fmt.Errorf("the selection hold replied %q", status)
}

func readHeldText(replies *bufio.Reader, size string) (string, error) {
	length, err := strconv.Atoi(size)
	if err != nil || length < 0 || length > maxHeldSelectionBytes {
		return "", fmt.Errorf("the selection hold replied a bad length %q", size)
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(replies, body); err != nil {
		return "", errHoldEnded
	}
	return string(body), nil
}

// isHoldVerdict reports an outcome the helper decided, after which the hold still runs.
func isHoldVerdict(err error) bool {
	return errors.Is(err, platform.ErrProtectedTarget) || errors.Is(err, platform.ErrDenied)
}

// Release closes admission before it returns, so no read command reaches the helper afterwards, then stops and reaps
// the helper on its own goroutine, so a caller on the UI thread never waits for it.
func (h *macHeldSelection) Release() {
	if h.closeAdmission() {
		go h.pipes.stop()
	}
}

func (h *macHeldSelection) closeAdmission() bool {
	h.admission.Lock()
	defer h.admission.Unlock()
	return h.released.CompareAndSwap(false, true)
}

// withinContext runs read until it returns or ctx ends; on ctx's end it calls cancel, which must end the read.
func withinContext(ctx context.Context, cancel func(), read func() (string, error)) (string, error) {
	type outcome struct {
		text string
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		text, err := read()
		done <- outcome{text, err}
	}()
	select {
	case result := <-done:
		return result.text, result.err
	case <-ctx.Done():
		cancel()
		return "", ctx.Err()
	}
}
