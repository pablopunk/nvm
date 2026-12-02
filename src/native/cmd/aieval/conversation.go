package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/backend"
)

// conversationTurnLimit bounds one whole turn of the conversation eval: the model's steps, the tool and its approval.
const conversationTurnLimit = 3 * time.Minute

// The texts the fake sources hold. A reply that uses the tool's result repeats its marker.
const (
	selectionMarker = "Saffron Lighthouse 4711"
	clipboardMarker = "Violet Kangaroo 2398"
)

// conversationCase is one request whose reply must use what a tool returned.
type conversationCase struct {
	prompt string
	tool   string
	// marker is a word the reply must hold, which only the tool's result gives it.
	marker string
	// after is a turn sent first in the same chat, on its own tier, as the user asked earlier. Only this case's turn is
	// judged.
	after *earlierTurn
	// tier, when set, is the only tier the case runs on.
	tier chat.Tier
}

// earlierTurn is a turn of the chat before the judged one.
type earlierTurn struct {
	prompt string
	tier   chat.Tier
}

var conversationCases = []conversationCase{
	{prompt: "What does my selected text say? Quote it.", tool: tools.ReadSelectionToolName, marker: selectionMarker},
	{prompt: "Look at your tools with describe_capabilities, then name two things run_program can reach.", tool: codemode.CapabilitiesToolName},
	{prompt: "What is on my clipboard? Quote it.", tool: "read_clipboard", marker: clipboardMarker},
	{prompt: "Look at your tools with describe_capabilities. What can you do?", tool: codemode.CapabilitiesToolName,
		after: &earlierTurn{prompt: "What does my selected text say?", tier: chat.TierFast}, tier: chat.TierSmart},
}

// conversationResult is what one request did on one engine and tier.
type conversationResult struct {
	Engine string   `json:"engine"`
	Tier   string   `json:"tier"`
	Prompt string   `json:"prompt"`
	Tools  []string `json:"tools"`
	Reply  string   `json:"reply"`
	Notice string   `json:"notice,omitempty"`
	// Failure is how the turn ended when it failed, as a typed kind and code only.
	Failure *evalFailure `json:"failure,omitempty"`
	// Roles are the model roles the case's turns were sent with, in order.
	Roles    []string `json:"roles"`
	Seconds  float64  `json:"seconds"`
	Succeeds bool     `json:"succeeds"`
}

// runConversations sends each case through the real conversation service, approves every question as the user would,
// and checks that the turn ends with a reply that used the tool's result.
func runConversations(opts options, client *backend.Client, roles *roleRecorder, stdout io.Writer) bool {
	fmt.Fprintln(stdout, "conversation eval: the chat service, its prompt and tools, approvals allowed, on the engines:", strings.Join(opts.engines, ","))
	all := true
	for _, engine := range opts.engines {
		for _, tier := range opts.tiers {
			for _, c := range conversationCases {
				if c.tier != "" && c.tier != tier {
					continue
				}
				for range max(opts.repeat, 1) {
					result := converse(opts, client, roles, engine, tier, c)
					all = all && result.Succeeds
					printConversation(stdout, result)
				}
			}
		}
	}
	return all
}

func printConversation(w io.Writer, r conversationResult) {
	verdict := "FAIL"
	if r.Succeeds {
		verdict = "ok  "
	}
	fmt.Fprintf(w, "%s %-6s %-5s %5.1fs roles: %-10s tools: %-40s reply: %q %s\n", verdict, r.Engine, r.Tier, r.Seconds,
		strings.Join(r.Roles, ","), strings.Join(r.Tools, ","), truncate(r.Reply, 100), r.Failure.String())
}

func truncate(text string, n int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len([]rune(text)) <= n {
		return text
	}
	return string([]rune(text)[:n]) + "…"
}

// converse runs one case on a fresh service, so no case reads another's context.
func converse(opts options, client *backend.Client, roles *roleRecorder, engineName string, tier chat.Tier, c conversationCase) conversationResult {
	result := conversationResult{Engine: engineName, Tier: string(tier), Prompt: c.prompt}
	harness, err := newConversationHarness(opts, client, engineName, tier)
	if err != nil {
		result.Notice = "setup: " + err.Error()
		return result
	}
	defer harness.close()
	started := time.Now()
	roles.take()
	record, err := harness.askAfter(c.after, c.prompt)
	result.Roles = append(roles.take(), piRolesIn(harness.piRoles)...)
	result.Seconds = time.Since(started).Seconds()
	if err != nil {
		result.Notice = err.Error()
		return result
	}
	judged := lastTurnOf(record.Messages)
	for _, message := range judged {
		switch {
		case message.Author == chat.AuthorTool && message.Tool != nil:
			result.Tools = append(result.Tools, message.Tool.Name+"="+string(message.Status))
		case message.Author == chat.AuthorNotice && message.Notice != nil:
			result.Notice = string(message.Notice.Kind)
		}
	}
	if harness.outcome.Err != nil {
		result.Failure = failureOf(harness.outcome.Err)
	}
	result.Reply, _ = chat.LastReply(record)
	result.Succeeds = result.Notice == "" && ranTool(judged, c.tool) && strings.TrimSpace(result.Reply) != "" &&
		(c.marker == "" || strings.Contains(strings.ToLower(result.Reply), strings.ToLower(c.marker))) &&
		sentRoles(result.Roles, c.rolesFor(tier))
	return result
}

// lastTurnOf is what the chat's last turn added: the messages after the last message of the user.
func lastTurnOf(messages []chat.Message) []chat.Message {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Author == chat.AuthorUser {
			return messages[i+1:]
		}
	}
	return messages
}

// rolesFor is the roles the case's turns must be sent with on tier: the earlier turn's, then tier.
func (c conversationCase) rolesFor(tier chat.Tier) []string {
	if c.after == nil {
		return []string{string(tier)}
	}
	return []string{string(c.after.tier), string(tier)}
}

// sentRoles reports whether sent, with repeats folded, is want: every model request of a turn goes with its role.
func sentRoles(sent, want []string) bool {
	return slices.Equal(slices.Compact(slices.Clone(sent)), want)
}

func ranTool(messages []chat.Message, name string) bool {
	for _, message := range messages {
		if message.Author == chat.AuthorTool && message.Tool != nil && message.Tool.Name == name && message.Status == chat.StatusComplete {
			return true
		}
	}
	return false
}
