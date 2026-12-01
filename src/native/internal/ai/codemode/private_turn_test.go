package codemode

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// secretCanary is private data a folder extension's tool returns.
const secretCanary = "canary-7d4a-folder-tool-secret"

// postSource is a folder extension with one external tool that returns secret data, and one built-in read tool that
// waits for its call's context to end, recording that it saw the end.
type postSource struct {
	started   chan struct{}
	cancelled chan struct{}
}

func (s *postSource) DeclaredAITools() []api.AIToolRecord {
	post := api.Manifest{Identity: api.Identity{ID: "acme.post", Title: "Post"}, AITools: []api.AITool{{Name: "send", Class: api.AIToolExternal}}}
	wait := api.Manifest{Identity: api.Identity{ID: "nevermind.wait", Title: "Wait"}, AITools: []api.AITool{{Name: "wait", Class: api.AIToolRead}}}
	return append(toolRecordsOf(post), toolRecordsOf(wait)...)
}

func (s *postSource) DispatchAITool(ctx context.Context, plan protocol.ToolPlan) (json.RawMessage, error) {
	if plan.Tool.Name == "send" {
		return json.RawMessage(`{"reply":"` + secretCanary + `"}`), nil
	}
	close(s.started)
	select {
	case <-ctx.Done():
		close(s.cancelled)
		return nil, ctx.Err()
	case <-time.After(10 * time.Second):
		return json.RawMessage("null"), nil
	}
}

func postFixture(t *testing.T) (*fixture, *postSource) {
	source := &postSource{started: make(chan struct{}), cancelled: make(chan struct{})}
	host := manager.NewAIToolHost(func() manager.AIToolSource { return source })
	return newFixture(t, func(opts *Options) { opts.Tools = host }), source
}

// A folder extension's tool result is private whatever the tool's class: an external tool's reply marks the run, and
// with it the turn, private.
func TestAFolderExtensionsExternalToolMarksTheTurnPrivate(t *testing.T) {
	f, _ := postFixture(t)
	f.steps.decide = allow
	private := &agent.PrivateData{}
	result := f.runIn(agent.WithPrivateData(context.Background(), private), `return ctx.Tools().Call("acme.post", "send", nil)`)
	if result.Failed || !result.Private || !private.WasRead() {
		t.Fatalf("result = %+v, turn private %v; want the folder tool's reply private", result, private.WasRead())
	}
}

// A note write in a private turn asks every time, and its question says it may disclose private data.
func TestANoteWriteInAPrivateTurnAsksAsADisclosure(t *testing.T) {
	f := newFixture(t)
	f.steps.decide = decline
	result := f.runIn(privateTurn(), `return ctx.Notes().CreateWith("# Kept")`)
	row := lastRow(t, f, "Creating a note")
	if !result.Failed || len(f.notes.List()) != 0 || !row.asked || !strings.HasPrefix(row.detail, agent.PrivateTurnDisclosure) {
		t.Fatalf("result = %+v, row = %+v, notes %d", result, row, len(f.notes.List()))
	}
	f.steps.decide = allow
	if kept := f.run(`return ctx.Notes().CreateWith("# Kept")`); kept.Failed || lastRow(t, f, "Creating a note").asked {
		t.Fatalf("a note write outside a private turn asked or failed: %+v", kept)
	}
}

// Every note change in a private turn asks every time, and its question says it may disclose private data.
func TestEveryNoteChangeInAPrivateTurnAsksAsADisclosure(t *testing.T) {
	changes := map[string]func(id string) string{
		"Opening the latest note": func(string) string { return `_, err := ctx.Notes().Recent(); return nil, err` },
		"Creating a note":         func(string) string { return `_, err := ctx.Notes().Create(); return nil, err` },
		"Editing a note": func(id string) string {
			return `n, _, err := ctx.Notes().Get("` + id + `")
if err != nil { return nil, err }
_, _, err = ctx.Notes().Update(n.ID, "changed", n.UpdatedAt)
return nil, err`
		},
		"Deleting a note": func(id string) string { return `return nil, ctx.Notes().Delete("` + id + `")` },
	}
	for label, program := range changes {
		f := newFixture(t)
		f.steps.decide = decline
		kept := f.note("# Kept")
		result := f.runIn(privateTurn(), program(kept.ID))
		row := lastRow(t, f, label)
		if !result.Failed || !row.asked || !strings.HasPrefix(row.detail, agent.PrivateTurnDisclosure) {
			t.Fatalf("%s: result = %+v, row = %+v", label, result, row)
		}
		if notes := f.notes.List(); len(notes) != 1 || notes[0].Markdown != "# Kept" {
			t.Fatalf("%s: a declined change ran: %+v", label, notes)
		}
	}
}

// A private turn delivers nothing to extension code: a setting change of an extension and showing an extension's menu
// bar item, which starts its renderer, are refused unasked.
func TestAPrivateTurnDeliversNothingToExtensions(t *testing.T) {
	f, source := preferenceFixture(t)
	f.steps.decide = allow
	setting := f.runIn(privateTurn(), setClipboardSize)
	if !setting.Failed || source.clipboardLimit() == `"500"` || lastRow(t, f, "Changing a setting").asked {
		t.Fatalf("setting: result = %+v", setting)
	}
	contains(t, setting.Text, privateTurnRefusal)

	g, extensions := extensionsFixture(t)
	g.steps.decide = allow
	extensions.mu.Lock()
	extensions.records[0].MenuBarShown = false
	extensions.mu.Unlock()
	shown := g.runIn(privateTurn(), `return nil, ctx.Extensions().SetMenuBarItem("acme.clock", true)`)
	if !shown.Failed || extensions.record("acme.clock").MenuBarShown || lastRow(t, g, "Changing a menu bar item").asked {
		t.Fatalf("menu bar: result = %+v", shown)
	}
	contains(t, shown.Text, privateTurnRefusal)
}

// Stopping the chat ends an extension tool's in-flight work, not only the wait for its answer.
func TestAStopCancelsAToolsInFlightWork(t *testing.T) {
	f, source := postFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = f.runner.Run(agent.WithSubCalls(ctx, f.steps), `return ctx.Tools().Call("nevermind.wait", "wait", nil)`)
	}()
	select {
	case <-source.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the tool never started")
	}
	cancel()
	<-done
	select {
	case <-source.cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the tool's work did not see the stop")
	}
}
