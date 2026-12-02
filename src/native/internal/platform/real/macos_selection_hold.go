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

	"github.com/pablopunk/nvm/native/internal/platform"
)

// selectionHoldSubcommand starts the helper process that keeps the focused element of the frontmost app.
const selectionHoldSubcommand = "selection-hold"

// helperExitProtected is the hold's exit code for a password, secure or unclassifiable field.
const helperExitProtected = 6

// maxHeldSelectionBytes bounds one reply; the helper cuts the selection below it.
const maxHeldSelectionBytes = 1 << 20

// holdPipes are the command and reply pipes of one running hold. stop ends the process and returns its exit code; it
// is safe to call more than once.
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

// HoldFocused starts a hold and waits for the helper to name what it holds. Any failure stops the helper.
func (m macSelectionSources) HoldFocused(ctx context.Context) (platform.HeldSelection, error) {
	pipes, err := m.start(m.binary, []string{selectionHoldSubcommand})
	if err != nil {
		return nil, fmt.Errorf("the selection hold could not start: %w", err)
	}
	line, err := withinContext(ctx, pipes.stop, func() (string, error) { return pipes.replies.ReadString('\n') })
	if err != nil {
		return nil, holdStartError(pipes.stop(), err)
	}
	source, err := parseHeldSource(line)
	if err == nil && source.PID == m.ownPID {
		err = fmt.Errorf("the app in front is Nevermind: %w", platform.ErrConflict)
	}
	if err != nil {
		pipes.stop()
		return nil, err
	}
	return &macHeldSelection{source: source, pipes: pipes}, nil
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
	case helperExitNoSelection, helperExitNotFrontmost:
		return fmt.Errorf("no focused element to hold: %w", platform.ErrNotFound)
	case helperExitProtected:
		return platform.ErrProtectedTarget
	}
	return fmt.Errorf("the selection hold ended with status %d: %w", exitCode, cause)
}

// macHeldSelection is one running hold. Reads are serialized; a read cut off by its context ends the hold.
type macHeldSelection struct {
	source   platform.SelectionSource
	mu       sync.Mutex
	pipes    holdPipes
	released bool
}

func (h *macHeldSelection) Source() platform.SelectionSource { return h.source }

// ReadSelectedText asks the helper to classify the held element again and read its selection.
func (h *macHeldSelection) ReadSelectedText(ctx context.Context) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.released {
		return "", platform.ErrTargetGone
	}
	if _, err := io.WriteString(h.pipes.commands, "read\n"); err != nil {
		h.releaseLocked()
		return "", platform.ErrTargetGone
	}
	text, err := withinContext(ctx, h.pipes.stop, func() (string, error) { return readHeldReply(h.pipes.replies) })
	if err != nil && !isHoldVerdict(err) {
		h.releaseLocked()
	}
	return text, err
}

// readHeldReply reads one reply: "text <bytes>" and the bytes, or one word for an outcome without text.
func readHeldReply(replies *bufio.Reader) (string, error) {
	line, err := replies.ReadString('\n')
	if err != nil {
		return "", platform.ErrTargetGone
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
		return "", platform.ErrTargetGone
	}
	return string(body), nil
}

// isHoldVerdict reports an outcome the helper decided, after which the hold still runs.
func isHoldVerdict(err error) bool {
	return errors.Is(err, platform.ErrProtectedTarget) || errors.Is(err, platform.ErrDenied)
}

// Release closes the hold; the helper lets the element go and exits.
func (h *macHeldSelection) Release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.releaseLocked()
}

func (h *macHeldSelection) releaseLocked() {
	if !h.released {
		h.released = true
		h.pipes.stop()
	}
}

// withinContext runs read until it returns or ctx ends; on ctx's end it stops the process, which ends the read.
func withinContext(ctx context.Context, stop func() int, read func() (string, error)) (string, error) {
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
		stop()
		return "", ctx.Err()
	}
}
