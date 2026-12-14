package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
)

// builderWriteTool is the builder's write tool as the transcript names it.
const builderWriteTool = "write_extension"

// builderResult is what one extension request did on one tier: the turn, the extension it installed, and how that
// extension behaved when the host ran it. The extension's files go next to it, for rendering and judging.
type builderResult struct {
	Case   string `json:"case"`
	Kind   string `json:"kind"`
	Prompt string `json:"prompt"`
	Tier   string `json:"tier"`
	// Model is the model the backend routed the tier to, as it named it.
	Model string `json:"model"`
	// Extension is the id of the extension the turn installed, empty when it installed none.
	Extension string `json:"extension,omitempty"`
	// Writes counts the write_extension calls and FailedWrites those the host refused, so a model that needs many fix
	// rounds scores lower than one that writes it right.
	Writes       int          `json:"writes"`
	FailedWrites int          `json:"failedWrites"`
	Tools        []string     `json:"tools"`
	Reply        string       `json:"reply"`
	Notice       string       `json:"notice,omitempty"`
	Failure      *evalFailure `json:"failure,omitempty"`
	// TurnSeconds is how long the user waited for the turn; Credits is what it cost the account.
	TurnSeconds float64 `json:"turnSeconds"`
	Credits     int     `json:"credits"`
	// Runtime is how the installed extension behaved.
	Runtime *extensionRuntime `json:"runtime,omitempty"`
	// SourceBytes is the size of the extension's Go files.
	SourceBytes int `json:"sourceBytes"`
}

// extensionRuntime is what the host saw when it started the extension and ran it as the palette would.
type extensionRuntime struct {
	Running  bool          `json:"running"`
	Problems []string      `json:"problems,omitempty"`
	Commands []commandRun  `json:"commands"`
	Widgets  *widgetRender `json:"widgets,omitempty"`
	// Search is the extension's answer to the case's query, typed into the palette.
	Search  *searchProbe `json:"search,omitempty"`
	Failure string       `json:"failure,omitempty"`
}

// commandRun is one command the extension declares and, for one that opens a view, what running it returned.
type commandRun struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Mode    string  `json:"mode,omitempty"`
	Ran     bool    `json:"ran"`
	View    string  `json:"view,omitempty"`
	Items   int     `json:"items,omitempty"`
	Failure string  `json:"failure,omitempty"`
	Millis  float64 `json:"millis"`
}

// searchProbe is one search of the palette's query: the rows the extension answered within the host's search budget.
type searchProbe struct {
	Query   string   `json:"query"`
	Items   int      `json:"items"`
	Titles  []string `json:"titles,omitempty"`
	Failure string   `json:"failure,omitempty"`
	Millis  float64  `json:"millis"`
}

// widgetRender is one render of the extension's widgets, as the strip under the search field does it.
type widgetRender struct {
	Count   int      `json:"count"`
	Kinds   []string `json:"kinds"`
	Failure string   `json:"failure,omitempty"`
	Millis  float64  `json:"millis"`
}

// runBuilder sends each extension request to a fresh builder chat on each tier and writes, under opts.outDir, one
// folder per tier and model with one folder per case: result.json and the installed extension's files.
func runBuilder(opts options, client *backend.Client, stdout io.Writer) bool {
	fmt.Fprintln(stdout, "builder eval: a fresh builder chat per request, the real checker and install, then the extension run as the palette runs it")
	cases := builderCases
	if len(opts.cases) > 0 {
		cases = nil
		for _, id := range opts.cases {
			if c, ok := builderCaseByID(id); ok {
				cases = append(cases, c)
			}
		}
	}
	all := true
	for _, tier := range opts.tiers {
		for _, c := range cases {
			for attempt := range max(opts.repeat, 1) {
				result := buildOne(opts, client, tier, c, attempt)
				all = all && result.Extension != "" && result.Runtime != nil && result.Runtime.Running
				printBuilder(stdout, result)
			}
		}
	}
	return all
}

func buildOne(opts options, client *backend.Client, tier chat.Tier, c builderCase, attempt int) builderResult {
	result := builderResult{Case: c.id, Kind: c.kind, Prompt: c.prompt, Tier: string(tier)}
	before, _ := client.ActiveModel(context.Background(), backend.ActiveModelQuery{Role: string(tier)})
	result.Model = before.ID
	harness, err := newBuilderHarness(client)
	if err != nil {
		result.Notice = "setup: " + err.Error()
		return result
	}
	defer harness.close()
	started := time.Now()
	record, err := harness.build(tier, c.prompt)
	result.TurnSeconds = time.Since(started).Seconds()
	if after, err := client.ActiveModel(context.Background(), backend.ActiveModelQuery{Role: string(tier)}); err == nil {
		result.Credits = creditsSpent(before.Credits, after.Credits)
	}
	if err != nil {
		result.Notice = err.Error()
	}
	for _, message := range record.Messages {
		switch {
		case message.Author == chat.AuthorTool && message.Tool != nil:
			result.Tools = append(result.Tools, message.Tool.Name+"="+string(message.Status))
			if message.Tool.Name == builderWriteTool {
				result.Writes++
				if message.Status != chat.StatusComplete {
					result.FailedWrites++
				}
			}
		case message.Author == chat.AuthorNotice && message.Notice != nil:
			result.Notice = string(message.Notice.Kind)
		}
	}
	if harness.outcome.Err != nil {
		result.Failure = failureOf(harness.outcome.Err)
	}
	result.Reply, _ = chat.LastReply(record)
	result.Extension = record.Extension
	dir := filepath.Join(opts.outDir, runFolder(result.Tier, result.Model), fmt.Sprintf("%s-%d", c.id, attempt+1))
	if result.Extension != "" {
		result.Runtime = probeExtension(harness.manager, result.Extension, c.query)
		result.SourceBytes = copyExtension(harness.manager, result.Extension, filepath.Join(dir, "extension"))
	}
	if opts.outDir != "" {
		writeJSON(filepath.Join(dir, "result.json"), result)
		writeTranscript(filepath.Join(dir, "transcript.txt"), record)
	}
	return result
}

// creditsSpent is how many credits the account lost between two balances, or 0 when either is unknown.
func creditsSpent(before, after *backend.CreditBalance) int {
	if before == nil || after == nil {
		return 0
	}
	return (before.Paid + before.Free) - (after.Paid + after.Free)
}

var unsafeFolderRunes = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// runFolder names the folder of one tier and model.
func runFolder(tier, model string) string {
	if model == "" {
		model = "unknown"
	}
	return tier + "-" + strings.Trim(unsafeFolderRunes.ReplaceAllString(model, "_"), "_")
}

// probeTimeout bounds each thing the probe asks of the extension, as the palette bounds what it waits for.
const probeTimeout = 20 * time.Second

// probeExtension starts the extension the turn installed and uses it as the palette would: it lists its commands, runs
// each one that opens a view, and renders its widgets once. A command that runs in the background or opens nothing is
// listed but not run, so the probe changes nothing outside the extension.
func probeExtension(m *manager.Manager, id, query string) *extensionRuntime {
	runtime := &extensionRuntime{}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	err := m.WaitFor(ctx, id, func(s supervisor.Status) bool {
		return s.State == supervisor.StateRunning || s.State == supervisor.StateFailed
	})
	for _, listing := range m.List() {
		if listing.ID == id {
			runtime.Problems = listing.Problems
			runtime.Running = listing.Runtime.State == supervisor.StateRunning
		}
	}
	if err != nil {
		runtime.Failure = err.Error()
	}
	for _, declared := range m.Commands(context.Background()) {
		if declared.ExtensionID != id {
			continue
		}
		if declared.Failure != nil {
			runtime.Failure = string(declared.Failure.Code) + ": " + declared.Failure.Message
		}
		for _, command := range declared.Commands {
			runtime.Commands = append(runtime.Commands, runCommand(m, id, command))
		}
	}
	runtime.Widgets = renderWidgets(m, id)
	if query != "" {
		runtime.Search = searchFor(m, id, query)
	}
	return runtime
}

// searchFor types query into the palette, as the user would, and keeps the extension's answer.
func searchFor(m *manager.Manager, id, query string) *searchProbe {
	probe := &searchProbe{Query: query}
	started := time.Now()
	for _, result := range m.Search(context.Background(), query) {
		if result.ExtensionID != id {
			continue
		}
		probe.Millis = float64(time.Since(started).Microseconds()) / 1000
		probe.Items = len(result.Items)
		for _, item := range result.Items {
			if len(probe.Titles) < 5 {
				probe.Titles = append(probe.Titles, item.Title)
			}
		}
		if result.Failure != nil {
			probe.Failure = string(result.Failure.Code) + ": " + result.Failure.Message
		}
		return probe
	}
	probe.Failure = "the extension answered no search"
	return probe
}

func runCommand(m *manager.Manager, id string, command api.Command) commandRun {
	run := commandRun{ID: command.ID, Title: command.Title, Mode: string(command.Mode)}
	if command.Mode != "" && command.Mode != api.ModeView {
		return run
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	started := time.Now()
	result, failure, err := m.Run(ctx, id, api.Invocation{Ref: api.ActionRef{ID: command.ID}})
	run.Millis = float64(time.Since(started).Microseconds()) / 1000
	run.Ran = true
	switch {
	case err != nil:
		run.Failure = err.Error()
	case failure != nil:
		run.Failure = string(failure.Code) + ": " + failure.Message
	case result.View != nil:
		run.View = string(result.View.Kind)
		run.Items = viewItems(*result.View)
	}
	return run
}

func renderWidgets(m *manager.Manager, id string) *widgetRender {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	started := time.Now()
	widgets, failure, err := m.Widgets(ctx, id)
	render := &widgetRender{Millis: float64(time.Since(started).Microseconds()) / 1000, Count: len(widgets)}
	switch {
	case err != nil:
		render.Failure = err.Error()
	case failure != nil:
		if (failure.Code == api.CodeUnsupported || failure.Code == api.CodeUnavailable) && len(widgets) == 0 {
			return nil
		}
		render.Failure = string(failure.Code) + ": " + failure.Message
	}
	for _, widget := range widgets {
		render.Kinds = append(render.Kinds, widgetKind(widget))
	}
	if render.Count == 0 && render.Failure == "" {
		return nil
	}
	return render
}

// widgetKind names the card type a widget fills.
func widgetKind(widget api.Widget) string {
	switch {
	case widget.Stat != nil:
		return "stat"
	case widget.List != nil:
		return "list"
	case widget.Gauge != nil:
		return "gauge"
	case widget.Trend != nil:
		return "trend"
	case widget.Media != nil:
		return "media"
	}
	return "none"
}

// viewItems counts the rows, tiles or fields a view opened with.
func viewItems(view api.View) int {
	data, _ := json.Marshal(view)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(data, &fields)
	for _, name := range []string{"items", "fields", "sections"} {
		var list []json.RawMessage
		if json.Unmarshal(fields[name], &list) == nil && len(list) > 0 {
			return len(list)
		}
	}
	return 0
}

// copyExtension copies the installed extension's folder to dir and returns the size of its Go source.
func copyExtension(m *manager.Manager, id, dir string) int {
	var source string
	for _, listing := range m.List() {
		if listing.ID == id {
			source = listing.Dir
		}
	}
	if source == "" {
		return 0
	}
	sourceBytes := 0
	_ = filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(source, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if strings.HasSuffix(path, ".go") {
			sourceBytes += len(data)
		}
		target := filepath.Join(dir, rel)
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		return os.WriteFile(target, data, 0o644)
	})
	return sourceBytes
}

func writeJSON(path string, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, data, 0o644)
}

// writeTranscript writes what the user saw of the turn: their request, each tool row and its outcome, and the reply.
func writeTranscript(path string, record chat.Chat) {
	var text strings.Builder
	for _, message := range record.Messages {
		switch {
		case message.Tool != nil:
			fmt.Fprintf(&text, "[tool %s %s] %s\n", message.Tool.Name, message.Status, truncate(message.Text, 600))
		case message.Notice != nil:
			fmt.Fprintf(&text, "[notice %s]\n", message.Notice.Kind)
		default:
			fmt.Fprintf(&text, "%s: %s\n", message.Author, message.Text)
		}
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte(text.String()), 0o644)
}

func printBuilder(w io.Writer, r builderResult) {
	verdict := "FAIL"
	if r.Extension != "" && r.Runtime != nil && r.Runtime.Running {
		verdict = "ok  "
	}
	views, failures := 0, 0
	if r.Runtime != nil {
		for _, command := range r.Runtime.Commands {
			if command.View != "" {
				views++
			}
			if command.Failure != "" {
				failures++
			}
		}
	}
	fmt.Fprintf(w, "%s %-5s %-28s %-18s %6.1fs %4dcr writes %d/%d views %d failures %d %s %s\n", verdict, r.Tier,
		truncate(r.Model, 28), r.Case, r.TurnSeconds, r.Credits, r.Writes-r.FailedWrites, r.Writes, views, failures,
		r.Notice, r.Failure.String())
}
