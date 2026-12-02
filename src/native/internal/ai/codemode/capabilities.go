package codemode

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// CapabilitiesToolName is the read-only tool that returns the capability index: what run_program can reach, fetched on
// demand so the index does not ride in every request.
const CapabilitiesToolName = "describe_capabilities"

// capabilityClassesLegend says what each class means for the user, once, above the services.
const capabilityClassesLegend = "Classes: read and write run without asking, but file changes always ask; sensitive-read asks, and the answer covers " +
	"that exact call for the turn; setting, external and destructive ask the user every time; " + classDecidedByTheTool +
	" is the class Tools().List reports, which the host enforces and may set above the extension's declared one. " +
	"After a private read, note edits, file writes and moves, and sends ask every time with a disclosure label, and extension code is refused. " +
	"A declined call returns an error: stop and say so.\n"

// CapabilitiesTool is the capability index as a tool. It reads only the gate's own table, so it never asks the user.
func CapabilitiesTool(offers Offers) agent.Tool {
	return agent.Tool{
		Name: CapabilitiesToolName,
		Description: "Lists what " + ToolName + " can reach in Nevermind: per service, its methods, the class that says whether " +
			"the user is asked, and one working example. Pass service for one.",
		Label:  "Reading what Nevermind can do",
		Schema: capabilitiesSchema(),
		Summarize: func(args json.RawMessage) string {
			var in capabilitiesArgs
			_ = json.Unmarshal(args, &in)
			return in.Service
		},
		Run: capabilitiesRun(offers),
	}
}

type capabilitiesArgs struct {
	Service string `json:"service"`
}

func capabilitiesSchema() json.RawMessage {
	accessors, _ := json.Marshal(guidedAccessors())
	return json.RawMessage(`{"type":"object","properties":{"service":{"type":"string","enum":` + string(accessors) +
		`}},"additionalProperties":false}`)
}

func capabilitiesRun(offers Offers) agent.RunFunc {
	return func(_ context.Context, args json.RawMessage) (agent.Result, error) {
		var in capabilitiesArgs
		if len(args) > 0 {
			if err := json.Unmarshal(args, &in); err != nil {
				return agent.Result{}, fmt.Errorf("the arguments do not fit %s: %w", CapabilitiesToolName, err)
			}
		}
		text, err := capabilityIndex(in.Service)
		if err != nil {
			return agent.Result{}, fmt.Errorf("%w%s", err, conversationToolHint(offers))
		}
		if in.Service == "" {
			text += conversationToolsNote(offers)
		}
		return agent.Result{Text: text, Outcome: "Read the capability index"}, nil
	}
}

// conversationToolHint points a model that looks for the selection or the screen in the index at the tools that read
// them, where offered.
func conversationToolHint(offers Offers) string {
	hints := conversationReadTools(offers)
	if len(hints) == 0 {
		return ""
	}
	return ", or " + strings.Join(hints, ", or ")
}

// conversationToolsNote ends the whole index with the reads that are tools of their own rather than services.
func conversationToolsNote(offers Offers) string {
	tools := conversationReadTools(offers)
	if len(tools) == 0 {
		return ""
	}
	return "\nOutside programs, use " + strings.Join(tools, " and ") + "; each read asks the user and makes the turn private.\n"
}

// conversationReadTools names the offered conversation tools that read what the user sees outside Nevermind.
func conversationReadTools(offers Offers) []string {
	var tools []string
	if offers.SelectionRead {
		tools = append(tools, "the "+readSelectionToolName+" tool for the selected text")
	}
	if offers.ScreenRead {
		tools = append(tools, "the "+readScreenToolName+" tool for the text on screen in the window the palette opened over")
	}
	return tools
}

// capabilityIndex is the index of every guided service, or of the one whose accessor is service.
func capabilityIndex(service string) (string, error) {
	var index strings.Builder
	index.WriteString(capabilityClassesLegend)
	found := false
	for _, guide := range serviceGuides() {
		if service != "" && !strings.EqualFold(service, guide.accessor) {
			continue
		}
		found = true
		index.WriteString(serviceIndex(guide))
	}
	if !found {
		return "", fmt.Errorf("no service %q; use one of %s", service, strings.Join(guidedAccessors(), ", "))
	}
	return index.String(), nil
}

// serviceIndex is one service's entry: its accessor, its methods grouped by class, its api reference when that rides in
// the index, and its example.
func serviceIndex(guide serviceGuide) string {
	var entry strings.Builder
	fmt.Fprintf(&entry, "\n## ctx.%s(): %s\n", guide.accessor, guide.reach)
	var classes []string
	byClass := map[string][]string{}
	for _, m := range methodsOf(guide.service) {
		if _, seen := byClass[m.class]; !seen {
			classes = append(classes, m.class)
		}
		byClass[m.class] = append(byClass[m.class], m.method)
	}
	for _, class := range classes {
		fmt.Fprintf(&entry, "%s: %s\n", class, strings.Join(byClass[class], ", "))
	}
	if api := gatedAPI(guide); api != "" {
		entry.WriteString("API:\n" + api)
	}
	entry.WriteString(indexNotes[guide.accessor])
	fmt.Fprintf(&entry, "Example, %s:\n%s\n", guide.exampleTitle, guide.example)
	return entry.String()
}
