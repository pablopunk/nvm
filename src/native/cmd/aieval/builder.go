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
	"github.com/pablopunk/nvm/native/internal/ext/manager"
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
	Runtime       *extensionRuntime `json:"runtime,omitempty"`
	ProbeFailures []string          `json:"probeFailures,omitempty"`
	// SourceBytes is the size of the extension's Go files.
	SourceBytes int `json:"sourceBytes"`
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
				all = all && builderPassed(result)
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
		result.Runtime = probeExtension(harness.manager, result.Extension, c)
		result.ProbeFailures = checkBuilderSurface(c, result.Runtime)
		if opts.outDir != "" {
			result.SourceBytes = copyExtension(harness.manager, result.Extension, filepath.Join(dir, "extension"))
		}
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
	if builderPassed(r) {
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
	for _, failure := range r.ProbeFailures {
		fmt.Fprintln(w, "  "+failure)
	}
}

func builderPassed(r builderResult) bool {
	return r.Failure == nil && r.Extension != "" && r.Runtime != nil && r.Runtime.Running && len(r.ProbeFailures) == 0
}
