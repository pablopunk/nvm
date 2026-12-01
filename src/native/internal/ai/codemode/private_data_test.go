package codemode

import (
	"context"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// extensionJobs is the scheduler with one job an extension's code answers, and a record of its runs.
type extensionJobs struct{ fakeJobs }

func (f *extensionJobs) List() []api.Job {
	return []api.Job{{ID: "host.index", Title: "Sync weather", Owner: api.JobOwnerExtension, Scope: "Weather", Enabled: false}}
}

// privateTurn is the record of a turn that already read private data, as a read_clipboard call earlier in the turn
// leaves it.
func privateTurn() context.Context {
	private := &agent.PrivateData{}
	private.MarkRead()
	return agent.WithPrivateData(context.Background(), private)
}

// A program that reads private data through a sensitive tool runs no extension tool after it, whatever its class: the
// second call is refused unasked and unrun, and the run's result is private.
func TestAToolCallAfterASensitiveReadIsRefused(t *testing.T) {
	f, source := toolsFixture(t)
	f.steps.decide = allow
	result := f.run(`if _, err := ctx.Tools().Call("acme.weather", "forecast", nil); err != nil {
	return nil, err
}
return ctx.Tools().Call("nevermind.snippets", "search-snippets", map[string]any{"query": "sig"})`)
	t.Logf("model reads: %s", result.Text)
	if ran := source.calls(); len(ran) != 1 || ran[0] != "acme.weather/forecast" {
		t.Fatalf("ran %v; want the sensitive read alone", ran)
	}
	contains(t, result.Text, privateTurnRefusal)
	if !result.Private {
		t.Fatal("a run that read private data returned a result that is not private")
	}
	if row := lastRow(t, f, "Using an extension tool"); row.asked {
		t.Fatalf("the refused call was put to the user: %+v", row)
	}
}

// A turn that read private data before this program runs no extension tool and no extension's job, while the host's
// own operations, such as a note, still run.
func TestAPrivateTurnRunsNoExtensionCode(t *testing.T) {
	f, source := toolsFixture(t)
	f.steps.decide = allow
	tool := f.runIn(privateTurn(), `return ctx.Tools().Call("nevermind.snippets", "search-snippets", map[string]any{"query": "sig"})`)
	if ran := source.calls(); !tool.Failed || len(ran) != 0 {
		t.Fatalf("tool: result = %+v, ran %v", tool, ran)
	}
	contains(t, tool.Text, privateTurnRefusal)

	jobs := &extensionJobs{}
	g := newFixture(t, func(opts *Options) { opts.Jobs = jobs })
	g.steps.decide = allow
	for _, body := range []string{`return nil, ctx.Jobs().Run("host.index")`, `return nil, ctx.Jobs().SetEnabled("host.index", true)`} {
		result := g.runIn(privateTurn(), body)
		if !result.Failed || jobs.ran != 0 || jobs.isEnabled() {
			t.Fatalf("%s: result = %+v, ran %d", body, result, jobs.ran)
		}
		contains(t, result.Text, privateTurnRefusal)
	}

	note := f.runIn(privateTurn(), `return ctx.Notes().CreateWith("# Kept")`)
	if note.Failed || len(f.notes.List()) != 1 {
		t.Fatalf("a host operation was refused in a private turn: %+v", note)
	}
}

// Each allowed effect runs once: a program that calls the same destructive tool twice asks twice.
func TestEachDestructiveCallAsksOnItsOwn(t *testing.T) {
	f, source := toolsFixture(t)
	f.steps.decide = allow
	result := f.run(deleteSignature[len("return "):] + "\n" + deleteSignature)
	asked := 0
	for _, row := range f.steps.snapshot() {
		if row.asked {
			asked++
		}
	}
	if result.Failed || asked != 2 || len(source.calls()) != 2 {
		t.Fatalf("result = %+v, asked %d, ran %v", result, asked, source.calls())
	}
}
