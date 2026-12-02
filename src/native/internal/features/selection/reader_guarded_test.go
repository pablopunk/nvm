package selection

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

var approvedEditor = platform.SelectionTarget{PID: 7, Window: "7:700"}

// recordingHold stands in for clipboard history: it records whether a borrow held it and the changes it owned.
type recordingHold struct {
	mu              sync.Mutex
	holds, releases int
	owned           []uint64
}

func (h *recordingHold) Hold() HistoryLease {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.holds++
	return recordingLease{h}
}

// state reads the counts under the lock, as a late copy settles on another goroutine.
func (h *recordingHold) state() (holds, releases int, owned []uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.holds, h.releases, slices.Clone(h.owned)
}

type recordingLease struct{ h *recordingHold }

func (l recordingLease) Own(count uint64) {
	l.h.mu.Lock()
	defer l.h.mu.Unlock()
	l.h.owned = append(l.h.owned, count)
}

func (l recordingLease) Release() {
	l.h.mu.Lock()
	defer l.h.mu.Unlock()
	l.h.releases++
}

// guardedRig is a reader over fakes with the user's text on the clipboard and the approved editor in front.
type guardedRig struct {
	set     *fake.Set
	reader  *Reader
	history *recordingHold
}

func newGuardedRig(t *testing.T) guardedRig {
	t.Helper()
	r := newReaderRig(t, nil)
	if err := r.set.Clipboard.WriteText("keep me"); err != nil {
		t.Fatal(err)
	}
	r.set.SelectedText.SetFront(approvedEditor)
	history := &recordingHold{}
	r.reader.history = history
	return guardedRig{set: r.set, reader: r.reader, history: history}
}

func (r guardedRig) read(ctx context.Context, stillCurrent func() error) (string, error) {
	return r.reader.ReadGuarded(ctx, GuardedRead{Source: fixSource, Target: approvedEditor, StillCurrent: stillCurrent})
}

func (r guardedRig) clipboard(t *testing.T) string {
	t.Helper()
	text, err := r.set.Clipboard.ReadText()
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestAGuardedReadCopiesFromTheApprovedWindowAndRestoresTheClipboard(t *testing.T) {
	r := newGuardedRig(t)
	r.set.SelectedText.Select("typed in Slack")

	text, err := r.read(context.Background(), nil)

	if err != nil || text != "typed in Slack" {
		t.Fatalf("ReadGuarded = %q, %v", text, err)
	}
	if got := r.clipboard(t); got != "keep me" {
		t.Fatalf("clipboard = %q; want the user's text back", got)
	}
	if targets := r.set.SelectedText.GuardedTargets(); len(targets) != 2 || targets[0] != approvedEditor || targets[1] != approvedEditor {
		t.Fatalf("guarded targets = %v; want the approved window for the read and the copy", targets)
	}
	if holds, releases, owned := r.history.state(); holds != 1 || releases != 1 || len(owned) != 3 {
		t.Fatalf("history held %d, released %d, owned %v; want one hold owning the marker, the copy and the restore",
			holds, releases, owned)
	}
}

// Finding 1: a read approved for one window never reads another app or window.
func TestAGuardedReadRefusesAnotherWindowInFront(t *testing.T) {
	r := newGuardedRig(t)
	r.set.SelectedText.Select("another window's words")
	r.set.SelectedText.SetFront(platform.SelectionTarget{PID: 7, Window: "7:701"})

	text, err := r.read(context.Background(), nil)

	if !errors.Is(err, platform.ErrConflict) || text != "" {
		t.Fatalf("ReadGuarded = %q, %v; want ErrConflict", text, err)
	}
	if len(r.set.SelectedText.Requests()) != 0 || r.history.holds != 0 || r.clipboard(t) != "keep me" {
		t.Fatal("a read for another window copied or touched the clipboard")
	}
}

// Finding 1: the window can change between the accessibility read and the copy; the copy checks it again.
func TestAGuardedCopyChecksTheWindowAgainRightBeforeItIsSent(t *testing.T) {
	r := newGuardedRig(t)
	r.set.SelectedText.Select("another window's words")
	switched := func() error {
		r.set.SelectedText.SetFront(platform.SelectionTarget{PID: 8, Window: "8:800"})
		return nil
	}

	text, err := r.read(context.Background(), switched)

	if !errors.Is(err, platform.ErrConflict) || text != "" || len(r.set.SelectedText.Requests()) != 0 {
		t.Fatalf("ReadGuarded = %q, %v, copies %v; want ErrConflict and no copy", text, err, r.set.SelectedText.Requests())
	}
	if got := r.clipboard(t); got != "keep me" {
		t.Fatalf("clipboard = %q; want the user's text back", got)
	}
}

// Finding 2: a copy of the user's during the read is a second change; it is refused and never overwritten.
func TestAUserCopyDuringTheReadIsRefusedAndKept(t *testing.T) {
	r := newGuardedRig(t)
	r.set.SelectedText.Select("selected words")
	r.set.SelectedText.AfterCopy(func() { _ = r.set.Clipboard.WriteText("the user's own copy") })

	text, err := r.read(context.Background(), nil)

	if !errors.Is(err, ErrClipboardChanged) || text != "" {
		t.Fatalf("ReadGuarded = %q, %v; want ErrClipboardChanged", text, err)
	}
	if got := r.clipboard(t); got != "the user's own copy" {
		t.Fatalf("clipboard = %q; want the user's copy left as it is", got)
	}
}

// Finding 2: a copy that holds no text is refused, and the clipboard comes back without the image.
func TestAnImageOnlyCopyIsRefusedAndTheClipboardComesBack(t *testing.T) {
	r := newGuardedRig(t)
	r.set.SelectedText.SelectImage([]byte("png"))

	text, err := r.read(context.Background(), nil)

	if !errors.Is(err, ErrCopiedNoText) || text != "" {
		t.Fatalf("ReadGuarded = %q, %v; want ErrCopiedNoText", text, err)
	}
	if got := r.clipboard(t); got != "keep me" {
		t.Fatalf("clipboard = %q; want the user's text back", got)
	}
	if _, err := r.set.Clipboard.ReadImagePNG(); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("the copied image stayed on the clipboard: %v", err)
	}
}

// Finding 3: the copy runs only after a positive check of the focused field.
func TestAGuardedCopyRefusesAFocusItCannotCheck(t *testing.T) {
	r := newGuardedRig(t)
	r.set.SelectedText.Select("maybe a password")
	r.set.SelectedText.LeaveFocusUnverified(true)

	text, err := r.read(context.Background(), nil)

	if !errors.Is(err, platform.ErrUnverifiedTarget) || text != "" || len(r.set.SelectedText.Requests()) != 0 {
		t.Fatalf("ReadGuarded = %q, %v, copies %v; want ErrUnverifiedTarget and no copy", text, err, r.set.SelectedText.Requests())
	}
	if got := r.clipboard(t); got != "keep me" {
		t.Fatalf("clipboard = %q; want the user's text back", got)
	}
}

// Finding 2: a clipboard without a change counter offers no guarded read at all.
func TestAGuardedReadNeedsAClipboardChangeCounter(t *testing.T) {
	set := fake.NewSet()
	if !SupportsGuardedRead(set.SelectedText, set.Clipboard) {
		t.Fatal("the fakes do not support the guarded read")
	}
	if SupportsGuardedRead(set.SelectedText, plainClipboard{set.Clipboard}) {
		t.Fatal("a clipboard without a counter supports the guarded read")
	}
}

// plainClipboard hides every optional extension of the fake clipboard.
type plainClipboard struct{ platform.Clipboard }

// Finding 5: an approval that no longer holds right before the copy sends nothing and puts the clipboard back.
func TestAReadWhoseSummonEndedBeforeTheCopySendsNothing(t *testing.T) {
	r := newGuardedRig(t)
	r.set.SelectedText.Select("selected words")
	checks := 0
	endedAtTheCopy := func() error {
		if checks++; checks > 1 {
			return ErrSummonChanged
		}
		return nil
	}

	text, err := r.read(context.Background(), endedAtTheCopy)

	if !errors.Is(err, ErrSummonChanged) || text != "" || len(r.set.SelectedText.Requests()) != 0 {
		t.Fatalf("ReadGuarded = %q, %v, copies %v; want ErrSummonChanged and no copy", text, err, r.set.SelectedText.Requests())
	}
	if got := r.clipboard(t); got != "keep me" {
		t.Fatalf("clipboard = %q; want the user's text back", got)
	}
}

// Finding 5: a cancelled read gives up waiting for the clipboard lock and touches nothing.
func TestACancelledReadGivesUpWaitingForTheLock(t *testing.T) {
	r := newGuardedRig(t)
	r.reader.mu.Lock()
	defer r.reader.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := r.read(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("ReadGuarded = %v; want context.Canceled", err)
	}
	if len(r.set.SelectedText.GuardedTargets()) != 0 || r.history.holds != 0 {
		t.Fatal("a cancelled read reached the app or the clipboard")
	}
}

// Finding 5: a read cancelled while it waits for the copy stops waiting and puts the clipboard back.
func TestACancelledReadStopsWaitingForTheCopy(t *testing.T) {
	r := newGuardedRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	r.set.SelectedText.AfterCopy(cancel)

	text, err := r.read(ctx, nil)

	if !errors.Is(err, context.Canceled) || text != "" {
		t.Fatalf("ReadGuarded = %q, %v; want context.Canceled", text, err)
	}
	if got := r.clipboard(t); got != "keep me" {
		t.Fatalf("clipboard = %q; want the user's text back", got)
	}
	if !slices.Contains(r.set.SelectedText.Requests(), "") {
		t.Fatal("the copy was not sent before the cancel")
	}
	r.awaitSettled(t)
}

// awaitSettled advances the clock until the late-copy settle releases the clipboard lock, then takes and frees it.
func (r guardedRig) awaitSettled(t *testing.T) {
	t.Helper()
	for range 10 * lateCopyPolls {
		select {
		case r.reader.mu <- struct{}{}:
			r.reader.mu.Unlock()
			return
		default:
		}
		r.set.Clock.Advance(pollInterval)
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the late copy never settled")
}

// A copy sent before the read was cancelled can land after it: the history stays held, that change is owned, and the
// clipboard is put back while it still shows it.
func TestALateCopyAfterACancelledReadIsKeptOutOfHistoryAndPutBack(t *testing.T) {
	r := newGuardedRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	r.set.SelectedText.AfterCopy(cancel)

	if _, err := r.read(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("ReadGuarded = %v; want context.Canceled", err)
	}
	if _, releases, _ := r.history.state(); releases != 0 {
		t.Fatal("the history was released while the sent copy could still land")
	}
	if err := r.set.Clipboard.WriteText("the selection, late"); err != nil {
		t.Fatal(err)
	}
	late, err := r.set.Clipboard.ChangeCount()
	if err != nil {
		t.Fatal(err)
	}
	r.awaitSettled(t)

	if got := r.clipboard(t); got != "keep me" {
		t.Fatalf("clipboard = %q; want the user's text back over the late copy", got)
	}
	holds, releases, owned := r.history.state()
	if holds != 1 || releases != 1 || !slices.Contains(owned, late) {
		t.Fatalf("history held %d, released %d, owned %v; want the late copy %d owned before one release",
			holds, releases, owned, late)
	}
}

// A read whose copy was seen settles nothing: the history is released when the read returns.
func TestASeenCopyReleasesTheHistoryAtOnce(t *testing.T) {
	r := newGuardedRig(t)
	r.set.SelectedText.Select("selected words")

	if _, err := r.read(context.Background(), nil); err != nil {
		t.Fatal(err)
	}

	if _, releases, _ := r.history.state(); releases != 1 {
		t.Fatalf("releases = %d; want the history released with the read", releases)
	}
}
