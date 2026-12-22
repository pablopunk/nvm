package app

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/desktop"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

func TestEveryShortcutSaveThatChangesTheDocumentAnnouncesOnce(t *testing.T) {
	changes := 0
	doc := notifyingDocument{Persistence: shortcuts.NewMemoryDocument(shortcuts.DefaultDocument("")), onChange: func() { changes++ }}
	set := func(accelerator string) {
		_ = doc.Update(func(d *shortcuts.Document) { d.Palette = accelerator })
	}
	set("Control+space")
	set("Control+space") // unchanged: no announcement
	set("")
	if changes != 2 {
		t.Fatalf("changes %d, want 2", changes)
	}
	_ = doc.Update(func(d *shortcuts.Document) { d.Actions["command:quick-notes"] = "Alt+N" })
	_ = doc.Update(func(d *shortcuts.Document) { delete(d.Actions, "command:quick-notes") })
	if changes != 4 {
		t.Fatalf("changes %d, want 4", changes)
	}
}

func TestNoDesktopSyncIsRequestedBeforeStartupKnowsWhichActionsRun(t *testing.T) {
	p := &App{} // a dispatch would panic: onUI is unset
	p.requestDesktopSync()
	if p.desktopSync.pending.Load() {
		t.Fatal("a sync was requested before startup was ready")
	}
}

func TestACollisionOrFailureIsReportedOncePerChange(t *testing.T) {
	var r problemReporter
	skipped := desktop.Outcome{Problem: "Alt+N was not added: your own bind uses it"}
	message := desktopProblem(skipped, nil)
	if message == "" || !r.shouldReport(message) {
		t.Fatalf("first report %q", message)
	}
	if r.shouldReport(desktopProblem(skipped, nil)) {
		t.Fatal("the same collision was reported twice")
	}
	if r.shouldReport(desktopProblem(desktop.Outcome{}, nil)) {
		t.Fatal("a clean sync reported")
	}
	if !r.shouldReport(message) {
		t.Fatal("the collision after a clean sync was not reported again")
	}
}
