package builder

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/fixtures"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/store"
)

// turnFixture runs real builder turns: a chat service over a fake streaming backend, the workshop's tools, and a UI
// queue the test drains, as the UI thread does.
type turnFixture struct {
	t          *testing.T
	transport  *fixtures.StreamingTransport
	svc        *chat.Service
	workshop   *Workshop
	extensions *fakeExtensions
	clock      *fake.Clock
	mu         sync.Mutex
	queue      []func()
	notify     chan struct{}
}

type turnToken string

func (t turnToken) Get() (string, error) { return string(t), nil }

// newTurnFixture builds the fixture over a fresh fake file system and clock.
func newTurnFixture(t *testing.T) *turnFixture {
	t.Helper()
	f := &turnFixture{t: t, transport: fixtures.NewStreamingTransport(), clock: fake.NewClock(), notify: make(chan struct{}, 1), extensions: newFakeExtensions()}
	set := fake.NewSet()
	logger, err := logx.New(set.FS, f.clock, "/logs", logx.Options{FlushInterval: time.Second, Level: logx.Debug})
	if err != nil {
		t.Fatalf("logx: %v", err)
	}
	t.Cleanup(func() { _ = logger.Close() })
	env, err := backend.NewEnvironment(backend.EnvironmentProduction, "", false)
	if err != nil {
		t.Fatalf("environment: %v", err)
	}
	client, err := backend.New(f.transport, logger, env, turnToken("test-token"),
		backend.WithClock(f.clock), backend.WithJitter(func(d time.Duration) time.Duration { return d }), backend.WithRetryPolicy(1, 0, 0))
	if err != nil {
		t.Fatalf("backend: %v", err)
	}
	st, err := store.Open(set.FS, f.clock, "/chats")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	var workshop *Workshop
	f.svc = chat.New(chat.Options{
		Store:        chat.OpenStore(st, f.clock),
		Clock:        f.clock,
		Client:       func() *backend.Client { return client },
		Connected:    func() bool { return true },
		Dispatch:     f.dispatch,
		Logger:       logger,
		BuilderTools: func(id string) chat.Toolset { return workshop.Toolset(id) },
		OnSettled:    func(id string, outcome chat.Outcome) { workshop.Settled(id, outcome) },
		SystemPrompt: func(c chat.Chat) string { return conversationPrompt(workshop, c) },
	})
	workshop = New(f.svc, f.extensions, f.dispatch)
	f.workshop = workshop
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go f.pump(stop)
	return f
}

// dispatch queues UI work for the pump, which runs it in order on its own goroutine: the UI thread of the fixture.
func (f *turnFixture) dispatch(fn func()) {
	f.mu.Lock()
	f.queue = append(f.queue, fn)
	f.mu.Unlock()
	select {
	case f.notify <- struct{}{}:
	default:
	}
}

// pump runs the queued UI work until the test ends.
func (f *turnFixture) pump(stop <-chan struct{}) {
	for {
		select {
		case <-f.notify:
			f.drain()
		case <-stop:
			return
		}
	}
}

// drain runs the queued UI work until none is left.
func (f *turnFixture) drain() {
	for {
		f.mu.Lock()
		if len(f.queue) == 0 {
			f.mu.Unlock()
			return
		}
		fn := f.queue[0]
		f.queue = f.queue[1:]
		f.mu.Unlock()
		fn()
	}
}

// onUI runs fn on the UI thread and waits for it.
func (f *turnFixture) onUI(fn func()) {
	done := make(chan struct{})
	f.dispatch(func() {
		fn()
		close(done)
	})
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		f.t.Fatal("the UI thread did not run the work")
	}
}

// awaitSettled waits until the chat is no longer answering, failing if the turn never settles.
func (f *turnFixture) awaitSettled(id string) {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		busy := false
		f.onUI(func() { busy = f.svc.Busy(id) })
		if !busy {
			return
		}
		if time.Now().After(deadline) {
			f.t.Fatal("the turn never settled")
		}
		time.Sleep(time.Millisecond)
	}
}

// nextReply returns the writer of the next model step the service opened.
func (f *turnFixture) nextReply() io.WriteCloser {
	f.t.Helper()
	select {
	case writer := <-f.transport.Replies():
		return writer
	case <-time.After(10 * time.Second):
		f.t.Fatal("no model step was requested")
	}
	return nil
}

// toolCallReply streams one model step that calls a tool and ends the stream.
func toolCallReply(writer io.Writer, id, name string, args any) {
	encoded, _ := json.Marshal(args)
	frames := []string{
		fmt.Sprintf(`data: {"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":%q,"type":"function","function":{"name":%q,"arguments":%q}}]}}]}`+"\n\n", id, name, string(encoded)),
		`data: {"object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n",
		fixtures.DoneFrame,
	}
	for _, frame := range frames {
		_, _ = io.WriteString(writer, frame)
	}
}

// turnRequestBudgetBytes bounds each request a builder turn sends with the terse reference. It is the size of the one
// request a turn used to send, with the full reference: a turn's requests must stay under it.
// Raised by 100 bytes for SavedDictation.Failure, and by 300 for Notes.Search and Notes.CreateWith,
// and by 150 for the platform-limited operations the terse reference lists, and by 400 for on-device dictation
// (DictationEngine, DeviceModel, InstallDeviceModel, RetryOn), and by 300 for the camera list, and by 250 for
// Shortcuts.Bindable, Set and Remove, and by 60 for the call a chat tool row names, and by 200 for Shortcuts.AddAlias
// and RemoveAlias, and by 60 for a setting's Choices, Min and Max, and by 470 for the extensions service, and by 560
// for the Preferences service, and by 40 for UpdateState.ReleaseNotes, and by 667 for extension AI tools
// (Manifest.AITools, the tool entry points and the Tools service), and by 30 for the settings status row
// (SettingRowStatus), and by 30 for ChatTool.ApprovalToken, the host's handle of a waiting tool's question, and by 40
// for ClipboardHistory.Copy, which puts a history item back on the clipboard through the host, and by 10 for
// ChatSpec.Draft, which fills a chat's composer once, and by 15 for Job.AlwaysOn. Files.Move and Files.Trash, the
// built-in AI's alone, stay out of the builder's reference and add nothing. Raised by 300 for the shell, notify and
// apps.control capabilities and the rules that say which calls need them, and by 120 for the rules of the permission
// prompt and pane and of the declarative shell action. Command arguments for `nvm run` (CommandArgument, its types and
// LaunchContext.Arguments) add 274. The app launch and quit triggers (AppEvent, AppEventKind, LaunchContext.AppEvents)
// add 317, the growth of the terse reference as the request encodes it. The MCP server credential and config actions
// add 356. The MCP tools extensions call (MCPTools, its payloads, the mcp capability and RequestMCPToolAccess) add 620,
// since the chat files attached by path took most of the remaining margin. The MCP server sign-in actions add 120.
// Microphones by priority (DictationStartOptions.DeviceIDs) and reorderable lists (View.OnReorder, Invocation.ItemIDs)
// add 60. The widget strip adds 420, and showing, hiding and ordering widgets 124. The rule that a declared capability
// is always granted, so System().HasCapability never probes it, adds 115: a live builder run checked
// HasCapability("network") and its weather widget never fetched. The on-device model's languages (DictationLanguage,
// DictationDeviceModel.Languages, DictationStartOptions.Language) add 110. The rule that a widget card shows its data
// itself, fetched in Widgets and kept in Cache, adds 160: a live weather widget showed only "Open for forecast". The
// extension's own icon (Manifest.Icon) and the rule that names it add 190. Any conversation now writes extensions: it
// reads the guide as a tool result, whose JSON escaping, with the conversation's own instruction and the guide tool,
// adds 1000. write_extension saying what an extension can do (run gh, use the network) adds 100: a live chat refused
// a widget of the user's open pull requests because it had no GitHub tool. Naming Shell().Exec and Network().Fetch in
// the rules, each installed extension's capabilities and the rule to reuse one that gets the data add 160: with the
// guide read, a live chat still said an extension could not reach GitHub, though the user's own PR extension runs gh.
// Widget actions, row actions, rings and charts in the terse reference, and the rule that fits a card's shape to its
// data, add 300. The closed set of card types (Stat, List, Gauge, Trend, Media and their slots) in the terse reference,
// and the rule that names each type's use and says write_extension renders the widgets once, add 440: a live PR widget
// put a repository in a row's accessory and squeezed every title to nothing.
// Asking AI about what the user looks at (ChatAction.Context, ChatContext and chat draft attachments) adds 360. The
// Raycast porting tools (fetch_raycast_extension and read_raycast_mapping) and the rule that names their workflow add 900.
// Scheduled runs (the schedule trigger, Schedules and Notification with its click action) add 980.
const turnRequestBudgetBytes = 49717 + 667 + 30 + 30 + 40 + 10 + 15 + 300 + 120 + 274 + 317 + 356 + 620 + 120 + 60 + 420 + 124 + 115 + 110 + 160 + 190 + 1000 + 100 + 160 + 300 + 440 + 360 + 900 + 980

// conversationPrompt is a conversation's instruction as the app builds it: the conversation's own, and for a chat that
// writes an extension the builder's guide and its extension's source too.
func conversationPrompt(workshop *Workshop, c chat.Chat) string {
	if !c.WritesExtension() {
		return chat.ConversationSystemPrompt
	}
	return chat.ConversationSystemPrompt + "\n\n" + workshop.SystemPrompt(c)
}

// TestBuilderTurnWritesWithThePreloadedReferenceAndBindsTheChat runs one turn of a plain conversation end to end on the
// fake backend: the model reads the guide, writes the extension through write_extension from the terse reference the
// guide carries, and then answers in a sentence. The extension is installed enabled, the chat is bound to it, and the
// transcript keeps no source. The turn takes three model requests, each under the turn request budget.
func TestBuilderTurnWritesWithThePreloadedReferenceAndBindsTheChat(t *testing.T) {
	f := newTurnFixture(t)
	var id string
	f.onUI(func() {
		record, err := f.svc.NewChat(chat.KindConversation, chat.TierSmart)
		if err != nil {
			t.Errorf("NewChat: %v", err)
		}
		id = record.ID
		if err := f.svc.Send(id, "a clock in the palette"); err != nil {
			t.Errorf("Send: %v", err)
		}
	})

	source := "package main\n\nfunc SearchItems(ctx api.Context, query string) ([]api.Item, error) { return nil, nil }\n"
	guide := f.nextReply()
	toolCallReply(guide, "call-0", guideToolName, map[string]any{})
	_ = guide.Close()

	first := f.nextReply()
	toolCallReply(first, "call-1", writeToolName, map[string]any{
		"manifest": `{"apiVersion":"1.0","id":"user.clock","title":"Clock","icon":"clock"}`,
		"source":   source,
	})
	_ = first.Close()

	second := f.nextReply()
	_, _ = io.WriteString(second, fixtures.StreamFrames("Installed the clock. It is not run yet.", 24)[0])
	_, _ = io.WriteString(second, fixtures.DoneFrame)
	_ = second.Close()
	f.awaitSettled(id)

	f.onUI(func() {
		stored, _ := f.svc.Chat(id)
		if stored.Extension != "user.clock" {
			t.Errorf("chat bound to %q, want user.clock", stored.Extension)
		}
		for _, message := range stored.Messages {
			if message.Author != chat.AuthorTool && strings.Contains(message.Text, "func SearchItems") {
				t.Errorf("the transcript shows the source: %q", message.Text)
			}
		}
	})
	if strings.Join(f.extensions.installs, ",") != "user.clock" {
		t.Fatalf("installs = %v, want user.clock installed once", f.extensions.installs)
	}
	guideBytes, writeBytes, answerBytes := len(f.transport.Body(0)), len(f.transport.Body(1)), len(f.transport.Body(2))
	t.Logf("builder turn: 3 model steps; request bytes %d, %d, %d; preloaded reference %d bytes; instructions %d bytes",
		guideBytes, writeBytes, answerBytes, len(apiReferenceCompact), len(instructionsText))
	if writeBytes < len(instructionsText) {
		t.Fatalf("the write request is %d bytes, shorter than the %d-byte guide it carries", writeBytes, len(instructionsText))
	}
	for step, bytes := range []int{guideBytes, writeBytes, answerBytes} {
		if bytes >= turnRequestBudgetBytes {
			t.Fatalf("request %d is %d bytes, over the %d-byte turn request budget", step, bytes, turnRequestBudgetBytes)
		}
	}
}
