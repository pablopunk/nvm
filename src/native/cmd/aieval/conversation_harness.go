package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ai/pi"
	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/store"
)

// conversationHarness is one chat service over the user's account and fake ports: an in-memory store, file system,
// shell and clipboard, so no tool reaches the computer. The UI thread is a queue this goroutine runs.
type conversationHarness struct {
	svc *chat.Service
	// engines are the pi engines by tier, created as a chat first uses the tier; nil when the native loop runs.
	engines map[chat.Tier]agent.Engine
	newPi   func(tier chat.Tier) agent.Engine
	tier    chat.Tier
	ui      *uiQueue
	dir     string
	// piRoles is the file the offline pi host notes the role of each model request in.
	piRoles string
	// outcome is how the last turn settled.
	outcome chat.Outcome
}

// harnessHome is the home folder of the fake file system.
const harnessHome = "/home/eval"

func newConversationHarness(opts options, client *backend.Client, engineName string, tier chat.Tier) (*conversationHarness, error) {
	dir, err := os.MkdirTemp("", "aieval-conversation")
	if err != nil {
		return nil, err
	}
	clock := real.NewPorts().Clock
	files := fake.NewFS()
	if err := files.MkdirAll(harnessHome, 0o700); err != nil {
		return nil, err
	}
	st, err := store.Open(files, clock, "/chats")
	if err != nil {
		return nil, err
	}
	set, err := fixtureTools(files)
	if err != nil {
		return nil, err
	}
	prompt := chat.ConversationSystemPrompt
	h := &conversationHarness{tier: tier, ui: newUIQueue(), dir: dir, piRoles: filepath.Join(dir, "pi-roles")}
	if engineName == "pi" {
		access, err := piAccessOf(client)
		if err != nil {
			return nil, err
		}
		host, err := offlinePiHost(dir, opts.piScript, h.piRoles, access.BaseURL)
		if err != nil {
			return nil, err
		}
		h.engines = map[chat.Tier]agent.Engine{}
		h.newPi = func(tier chat.Tier) agent.Engine {
			return pi.New(pi.Options{
				Worker:       real.NewWorker(),
				Runtime:      func() (pi.Runtime, error) { return pi.Runtime{Node: opts.piNode, Script: host}, nil },
				Access:       func() (pi.Access, error) { return piAccessOf(client) },
				Tools:        set.Tools.All(),
				System:       func() string { return prompt },
				Role:         string(tier),
				WorkspaceDir: filepath.Join(dir, "pi", string(tier), "workspace"),
				AgentDir:     filepath.Join(dir, "pi", string(tier), "agent"),
			})
		}
	}
	h.svc = chat.New(chat.Options{
		Store:        chat.OpenStore(st, clock),
		Clock:        clock,
		Client:       func() *backend.Client { return client },
		Connected:    func() bool { return true },
		Dispatch:     h.ui.dispatch,
		SystemPrompt: func(chat.Chat) string { return prompt },
		Tools:        chat.Toolset{Registry: set.Tools, Policy: fixtureOnlyPolicy{inner: set.Policy}},
		Engine:       h.engineOf,
		OnSettled:    func(_ string, outcome chat.Outcome) { h.outcome = outcome },
	})
	return h, nil
}

// fixtureTools are the conversation's tools over fake ports: the fake file system, a shell that runs nothing, a
// clipboard that holds clipboardMarker and a selection that holds selectionMarker. run_program has no runner.
func fixtureTools(files *fake.FS) (tools.Set, error) {
	clipboard := fake.NewClipboard()
	if err := clipboard.WriteText(clipboardMarker); err != nil {
		return tools.Set{}, err
	}
	return fixtureStandardTools(files, clipboard, markedSelection{}, nil)
}

func fixtureStandardTools(files *fake.FS, clipboard platform.Clipboard, selection tools.Selection, runner *codemode.Runner) (tools.Set, error) {
	return tools.Standard(tools.Deps{Home: harnessHome, FS: files, Shell: fake.NewShell(), Clipboard: clipboard,
		Selection: selection, Screen: evalScreen{}, Canonicalize: func(path string) (string, error) { return path, nil },
		Extra: []agent.Tool{codemode.Tool(runner), codemode.CapabilitiesTool(evalOffers)}})
}

// engineOf is the engine of the chat's tier: a pi engine of that role, or nil for the native loop. A tier change in a
// chat therefore reaches the model with the new role, as the app's own engines do.
func (h *conversationHarness) engineOf(c chat.Chat) agent.Engine {
	if h.newPi == nil {
		return nil
	}
	engine, ok := h.engines[c.Tier]
	if !ok {
		engine = h.newPi(c.Tier)
		h.engines[c.Tier] = engine
	}
	return engine
}

func piAccessOf(client *backend.Client) (pi.Access, error) {
	baseURL, token, headers, err := client.PiAccess()
	return pi.Access{BaseURL: baseURL, Token: token, Headers: headers}, err
}

func (h *conversationHarness) close() {
	for _, engine := range h.engines {
		engine.(*pi.Engine).Close()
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

// ask sends prompt as the user and returns the chat once the turn settled. A question about a fixture tool is
// allowed; any other is refused, though fixtureOnlyPolicy already refuses those calls before they ask.
func (h *conversationHarness) ask(id, prompt string) (chat.Chat, error) {
	return h.askWithin(id, prompt, conversationTurnLimit)
}

// askWithin is ask with the time the turn has to settle.
func (h *conversationHarness) askWithin(id, prompt string, limit time.Duration) (chat.Chat, error) {
	if err := h.svc.Send(id, prompt); err != nil {
		return chat.Chat{}, err
	}
	deadline := time.After(limit)
	for {
		h.ui.drain()
		if pending, ok := h.svc.PendingApproval(id); ok {
			h.answer(pending)
			continue
		}
		if !h.svc.Busy(id) {
			settled, _ := h.svc.Chat(id)
			return settled, nil
		}
		select {
		case <-h.ui.notify:
		case <-deadline:
			h.svc.Stop(id)
			return chat.Chat{}, errConversationTimedOut
		}
	}
}

// answer allows the pending question only when it asks about a fixture tool.
func (h *conversationHarness) answer(pending chat.Approval) {
	record, _ := h.svc.Chat(pending.ChatID)
	for _, message := range record.Messages {
		if message.Tool != nil && message.Tool.CallID == pending.CallID && fixtureToolNames[message.Tool.Name] {
			_ = h.svc.Approve(pending)
			return
		}
	}
	_ = h.svc.Refuse(pending.ChatID, pending.CallID)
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
