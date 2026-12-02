package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ai/pi"
	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/store"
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
	Failure  *evalFailure `json:"failure,omitempty"`
	Seconds  float64      `json:"seconds"`
	Succeeds bool         `json:"succeeds"`
}

// runConversations sends each case through the real conversation service, approves every question as the user would,
// and checks that the turn ends with a reply that used the tool's result.
func runConversations(opts options, client *backend.Client, stdout io.Writer) bool {
	fmt.Fprintln(stdout, "conversation eval: the chat service, its prompt and tools, approvals allowed, on the engines:", strings.Join(opts.engines, ","))
	all := true
	for _, engine := range opts.engines {
		for _, tier := range opts.tiers {
			for _, c := range conversationCases {
				if c.tier != "" && c.tier != tier {
					continue
				}
				for range max(opts.repeat, 1) {
					result := converse(opts, client, engine, tier, c)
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
	fmt.Fprintf(w, "%s %-6s %-5s %5.1fs tools: %-40s reply: %q %s\n", verdict, r.Engine, r.Tier, r.Seconds,
		strings.Join(r.Tools, ","), truncate(r.Reply, 100), r.Failure.String())
}

func truncate(text string, n int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len([]rune(text)) <= n {
		return text
	}
	return string([]rune(text)[:n]) + "…"
}

// converse runs one case on a fresh service, so no case reads another's context.
func converse(opts options, client *backend.Client, engineName string, tier chat.Tier, c conversationCase) conversationResult {
	result := conversationResult{Engine: engineName, Tier: string(tier), Prompt: c.prompt}
	harness, err := newConversationHarness(opts, client, engineName, tier)
	if err != nil {
		result.Notice = "setup: " + err.Error()
		return result
	}
	defer harness.close()
	started := time.Now()
	record, err := harness.askAfter(c.after, c.prompt)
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
		(c.marker == "" || strings.Contains(strings.ToLower(result.Reply), strings.ToLower(c.marker)))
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

func ranTool(messages []chat.Message, name string) bool {
	for _, message := range messages {
		if message.Author == chat.AuthorTool && message.Tool != nil && message.Tool.Name == name && message.Status == chat.StatusComplete {
			return true
		}
	}
	return false
}

// conversationHarness is one chat service over a throwaway store, the user's account and fake sources, with the UI
// thread as a queue this goroutine runs.
type conversationHarness struct {
	svc    *chat.Service
	engine *pi.Engine
	tier   chat.Tier
	ui     *uiQueue
	dir    string
	// outcome is how the last turn settled.
	outcome chat.Outcome
}

func newConversationHarness(opts options, client *backend.Client, engineName string, tier chat.Tier) (*conversationHarness, error) {
	dir, err := os.MkdirTemp("", "aieval-conversation")
	if err != nil {
		return nil, err
	}
	ports := real.NewPorts()
	st, err := store.Open(ports.FS, ports.Clock, filepath.Join(dir, "chats"))
	if err != nil {
		return nil, err
	}
	clipboard := fake.NewClipboard()
	_ = clipboard.WriteText(clipboardMarker)
	home := filepath.Join(dir, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	set, err := tools.Standard(tools.Deps{Home: home, FS: ports.FS, Shell: ports.Shell, Clipboard: clipboard,
		Selection: markedSelection{}, Screen: evalScreen{}, Canonicalize: filepath.EvalSymlinks,
		Extra: []agent.Tool{codemode.Tool(nil), codemode.CapabilitiesTool(evalOffers)}})
	if err != nil {
		return nil, err
	}
	prompt := codemode.ConversationSystemPrompt(chat.ConversationSystemPrompt, evalOffers)
	h := &conversationHarness{tier: tier, ui: newUIQueue(), dir: dir}
	if engineName == "pi" {
		h.engine = pi.New(pi.Options{
			Worker:       real.NewWorker(),
			Runtime:      func() (pi.Runtime, error) { return pi.Runtime{Node: opts.piNode, Script: opts.piScript}, nil },
			Access:       func() (pi.Access, error) { return piAccessOf(client) },
			Tools:        set.Tools.All(),
			System:       func() string { return prompt },
			Role:         string(tier),
			WorkspaceDir: filepath.Join(dir, "pi", "workspace"),
			AgentDir:     filepath.Join(dir, "pi", "agent"),
		})
	}
	h.svc = chat.New(chat.Options{
		Store:        chat.OpenStore(st, ports.Clock),
		Clock:        ports.Clock,
		Client:       func() *backend.Client { return client },
		Connected:    func() bool { return true },
		Dispatch:     h.ui.dispatch,
		SystemPrompt: func(chat.Chat) string { return prompt },
		Tools:        chat.Toolset{Registry: set.Tools, Policy: set.Policy},
		Engine:       h.engineOf,
		OnSettled:    func(_ string, outcome chat.Outcome) { h.outcome = outcome },
	})
	return h, nil
}

func (h *conversationHarness) engineOf(chat.Chat) agent.Engine {
	if h.engine == nil {
		return nil
	}
	return h.engine
}

func piAccessOf(client *backend.Client) (pi.Access, error) {
	baseURL, token, headers, err := client.PiAccess()
	return pi.Access{BaseURL: baseURL, Token: token, Headers: headers}, err
}

func (h *conversationHarness) close() {
	if h.engine != nil {
		h.engine.Close()
	}
	_ = os.RemoveAll(h.dir)
}

var errConversationTimedOut = errors.New("the turn did not settle in time")

// askAfter sends the earlier turn, when there is one, then prompt on the harness's tier, in one chat, and returns the
// chat once the last turn settled.
func (h *conversationHarness) askAfter(earlier *earlierTurn, prompt string) (chat.Chat, error) {
	record, err := h.svc.NewChat(chat.KindConversation, h.tier)
	if err != nil {
		return chat.Chat{}, err
	}
	if earlier != nil {
		if err := h.svc.SetTier(record.ID, earlier.tier); err != nil {
			return chat.Chat{}, err
		}
		if _, err := h.ask(record.ID, earlier.prompt); err != nil {
			return chat.Chat{}, err
		}
		if err := h.svc.SetTier(record.ID, h.tier); err != nil {
			return chat.Chat{}, err
		}
	}
	return h.ask(record.ID, prompt)
}

// ask sends prompt as the user, allows every question the turn asks, and returns the chat once the turn settled.
func (h *conversationHarness) ask(id, prompt string) (chat.Chat, error) {
	record := chat.Chat{ID: id}
	if err := h.svc.Send(record.ID, prompt); err != nil {
		return chat.Chat{}, err
	}
	deadline := time.After(conversationTurnLimit)
	for {
		h.ui.drain()
		if pending, ok := h.svc.PendingApproval(record.ID); ok {
			_ = h.svc.Approve(pending)
			continue
		}
		if !h.svc.Busy(record.ID) {
			settled, _ := h.svc.Chat(record.ID)
			return settled, nil
		}
		select {
		case <-h.ui.notify:
		case <-deadline:
			h.svc.Stop(record.ID)
			return chat.Chat{}, errConversationTimedOut
		}
	}
}

// uiQueue is the UI thread of the harness: the service dispatches onto it and the harness goroutine runs it.
type uiQueue struct {
	mu     sync.Mutex
	fns    []func()
	notify chan struct{}
}

func newUIQueue() *uiQueue {
	return &uiQueue{notify: make(chan struct{}, 1)}
}

func (q *uiQueue) dispatch(fn func()) {
	q.mu.Lock()
	q.fns = append(q.fns, fn)
	q.mu.Unlock()
	select {
	case q.notify <- struct{}{}:
	default:
	}
}

func (q *uiQueue) drain() {
	for {
		q.mu.Lock()
		if len(q.fns) == 0 {
			q.mu.Unlock()
			return
		}
		fn := q.fns[0]
		q.fns = q.fns[1:]
		q.mu.Unlock()
		fn()
	}
}

// markedSelection is a summon over an app whose selected text is selectionMarker.
type markedSelection struct{}

func (markedSelection) Current(context.Context) (selection.Summon, error) {
	return selection.Summon{Generation: 1, App: platform.WindowApp{PID: 1, Name: "TextEdit"}}, nil
}

func (markedSelection) Read(context.Context, selection.Summon) (string, error) {
	return "The selected note reads: " + selectionMarker + ".", nil
}
