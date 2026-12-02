package selection

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

var (
	textEdit = platform.SelectionSource{AppName: "TextEdit", AppID: "com.apple.TextEdit", PID: 412, LaunchedAt: "1", WindowTitle: "Notes"}
	terminal = platform.SelectionSource{AppName: "Terminal", AppID: "com.apple.Terminal", PID: 99, LaunchedAt: "2"}
)

func TestASummonReadsTheFieldItHeldAfterTheFocusMoved(t *testing.T) {
	sources := fake.NewSelectionSources()
	sources.Focus(textEdit, "this are fine")
	summons := NewSummons(sources)
	summons.Begin(fake.FrontApp(textEdit))
	summon, err := summons.Current()
	if err != nil || summon.Source != textEdit {
		t.Fatalf("Current = %+v, %v", summon, err)
	}
	sources.Focus(terminal, "rm -rf ~")
	if text, err := summons.Read(context.Background(), summon); err != nil || text != "this are fine" {
		t.Fatalf("Read = %q, %v; want the held field's selection", text, err)
	}
}

func TestACallBoundToAnEarlierSummonReadsNothing(t *testing.T) {
	sources := fake.NewSelectionSources()
	sources.Focus(textEdit, "first")
	summons := NewSummons(sources)
	summons.Begin(fake.FrontApp(textEdit))
	first, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
	sources.Focus(terminal, "second")
	summons.Begin(fake.FrontApp(terminal))
	if second, err := summons.Current(); err != nil || second.Generation == first.Generation {
		t.Fatalf("summon B = %+v, %v", second, err)
	}
	if _, err := summons.Read(context.Background(), first); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read for summon A after summon B = %v; want ErrSummonChanged", err)
	}
	holds := sources.Holds()
	waitUntil(t, holds[0].Released)
	if holds[0].Reads() != 0 || holds[1].Reads() != 0 {
		t.Fatalf("summon A released %v, reads A %d, B %d", holds[0].Released(), holds[0].Reads(), holds[1].Reads())
	}
}

func TestTheEndOfASummonRefusesItsCallsAndLetsTheFieldGo(t *testing.T) {
	sources := fake.NewSelectionSources()
	sources.Focus(textEdit, "words")
	summons := NewSummons(sources)
	summons.Begin(fake.FrontApp(textEdit))
	summon, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
	summons.End()
	if _, err := summons.Read(context.Background(), summon); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read after the summon ended = %v; want ErrSummonChanged", err)
	}
	if _, err := summons.Current(); !errors.Is(err, ErrNoRecordedSource) {
		t.Fatalf("Current after the end = %v; want ErrNoRecordedSource", err)
	}
	hold := sources.Holds()[0]
	waitUntil(t, hold.Released)
	if hold.Reads() != 0 {
		t.Fatalf("released %v, reads %d", hold.Released(), hold.Reads())
	}
}

func TestAFailedCaptureRefusesWithoutFallingBackToTheApp(t *testing.T) {
	for cause, want := range map[error]error{
		platform.ErrNotFound:        ErrNoRecordedSource,
		platform.ErrConflict:        ErrNoRecordedSource,
		platform.ErrProtectedTarget: ErrProtectedField,
		platform.ErrDenied:          ErrSelectionDenied,
		platform.ErrUnsupported:     ErrNoRecordedSource,
	} {
		sources := fake.NewSelectionSources()
		sources.Fail(cause)
		summons := NewSummons(sources)
		summons.Begin(fake.FrontApp(textEdit))
		if summon, err := summons.Current(); !errors.Is(err, want) {
			t.Errorf("%v: Current = %+v, %v; want %v", cause, summon, err, want)
		}
	}
}

func TestAProtectedFieldIsRefusedAtTheRead(t *testing.T) {
	sources := fake.NewSelectionSources()
	field := sources.Focus(textEdit, "hunter2")
	summons := NewSummons(sources)
	summons.Begin(fake.FrontApp(textEdit))
	summon, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
	field.Protect()
	if text, err := summons.Read(context.Background(), summon); !errors.Is(err, ErrProtectedField) || text != "" {
		t.Fatalf("Read = %q, %v; want ErrProtectedField", text, err)
	}
}

func TestWithoutASummonNothingIsRecorded(t *testing.T) {
	summons := NewSummons(fake.NewSelectionSources())
	if _, err := summons.Current(); !errors.Is(err, ErrNoRecordedSource) {
		t.Fatalf("Current = %v", err)
	}
	if _, err := summons.Read(context.Background(), Summon{Generation: 1}); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read = %v", err)
	}
}

func TestAnotherAppInFrontAtCaptureRefuses(t *testing.T) {
	sources := fake.NewSelectionSources()
	sources.Focus(terminal, "rm -rf ~")
	summons := NewSummons(sources)
	summons.Begin(fake.FrontApp(textEdit))
	if _, err := summons.Current(); !errors.Is(err, ErrNoRecordedSource) {
		t.Fatalf("Current = %v; want ErrNoRecordedSource", err)
	}
	if holds := sources.Holds(); len(holds) != 0 {
		t.Fatalf("held %d fields of another app", len(holds))
	}
}

func TestASummonWithoutAnAppInFrontHoldsNothing(t *testing.T) {
	sources := fake.NewSelectionSources()
	sources.Focus(textEdit, "words")
	summons := NewSummons(sources)
	summons.Begin(platform.WindowApp{})
	if _, err := summons.Current(); !errors.Is(err, ErrNoRecordedSource) || len(sources.Holds()) != 0 {
		t.Fatalf("Current = %v, holds %d", err, len(sources.Holds()))
	}
}

// A hide ends the summon while a read is stuck in the app: the end returns at once and the late reply is dropped.
func TestTheEndDoesNotWaitForAReadAndDropsItsReply(t *testing.T) {
	sources := fake.NewSelectionSources()
	field := sources.Focus(textEdit, "late words")
	summons := NewSummons(sources)
	summons.Begin(fake.FrontApp(textEdit))
	summon, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
	resume := field.StallReads()
	defer resume()
	type outcome struct {
		text string
		err  error
	}
	read := make(chan outcome, 1)
	go func() {
		text, err := summons.Read(context.Background(), summon)
		read <- outcome{text, err}
	}()
	waitUntil(t, func() bool { return sources.Holds()[0].Reads() == 1 })

	ended := make(chan struct{})
	go func() {
		summons.End()
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("End waited for the stuck read")
	}
	resume()
	if result := <-read; result.text != "" || !errors.Is(result.err, ErrSummonChanged) {
		t.Fatalf("Read = %q, %v; want the reply dropped", result.text, result.err)
	}
	waitUntil(t, func() bool { return sources.Holds()[0].Released() })
}

func waitUntil(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(time.Millisecond)
	}
}
