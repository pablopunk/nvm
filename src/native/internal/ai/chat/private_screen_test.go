package chat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/features/screentext"
	"github.com/pablopunk/nvm/native/internal/fixtures"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

// screenCanary is text a window showed, such as an error with a token in it.
const screenCanary = "canary-91ad-window-text"

// windowTitleCanary is the title of the window, which can name a private document.
const windowTitleCanary = "canary-5e2f-title.txt"

// readScreenTool is the real read_screen over a fake window showing the canary.
func readScreenTool(t *testing.T) Toolset {
	t.Helper()
	windows := fake.NewScreenWindows()
	window := platform.ScreenWindow{AppName: "Terminal", PID: 9, Launch: 1700, Number: 12, Title: windowTitleCanary}
	windows.Show(window)
	recognizer := fake.NewTextRecognizer()
	recognizer.ScriptEvery(platform.TextResult{Text: "error: " + screenCanary})
	reader := ocr.New(ocr.Deps{Text: recognizer, Windows: windows, FS: fake.NewFS(), WindowCaptureDir: testpath.Abs("cache", "screen-reads")})
	summons := screentext.NewSummons(windows, reader)
	summons.Begin(platform.WindowApp{PID: window.PID})
	home := testpath.Abs("home", "u")
	set, err := tools.Standard(tools.Deps{
		Home: home, FS: fake.NewFS(), Shell: fake.NewShell(), Clipboard: fake.NewClipboard(), Screen: summons,
		Canonicalize: func(path string) (string, error) { return path, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return Toolset{Registry: set.Tools, Policy: set.Policy}
}

// askedToReadTheScreen is a chat whose read_screen call waits for the user's answer.
func askedToReadTheScreen(t *testing.T) (*fixture, *fixtures.ScriptedBackend, string) {
	t.Helper()
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "s1", Name: tools.ReadScreenToolName, Arguments: []string{`{}`}}),
		fixtures.TextReply("The error says "+screenCanary),
	)
	f := newScriptedFixture(t, readScreenTool(t), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "read the error in that window"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	return f, backend, chat.ID
}

// savedTranscript is everything the store keeps of every chat.
func (f *fixture) savedTranscript() string {
	f.t.Helper()
	saved, err := f.store.All()
	if err != nil {
		f.t.Fatal(err)
	}
	raw, _ := json.Marshal(saved)
	return string(raw)
}

// The question names the window in the open chat while the store keeps only a stub of it, from the first write on.
func TestTheWindowTitleIsLiveOnlyWhileTheUserIsAsked(t *testing.T) {
	f, _, id := askedToReadTheScreen(t)
	live, _ := json.Marshal(f.messages(id))
	if !strings.Contains(string(live), windowTitleCanary) {
		t.Fatal("the open chat does not name the window the user is asked about")
	}
	if strings.Contains(f.savedTranscript(), windowTitleCanary) {
		t.Fatal("the saved transcript names the window while the user is asked")
	}
}

func TestTheWindowTitleIsNeverKeptAfterARefusalOrAStop(t *testing.T) {
	for name, settle := range map[string]func(f *fixture, id string){
		"refused": func(f *fixture, id string) {
			if err := f.answerWaiting(id, false); err != nil {
				f.t.Fatal(err)
			}
		},
		"stopped": func(f *fixture, id string) { f.svc.Stop(id) },
	} {
		t.Run(name, func(t *testing.T) {
			f, _, id := askedToReadTheScreen(t)
			settle(f, id)
			f.awaitTurn(id)
			if saved := f.savedTranscript(); strings.Contains(saved, windowTitleCanary) {
				t.Fatalf("the saved transcript names the window: %s", saved)
			}
		})
	}
}

// The text read_screen returns reaches the model in its turn, and the saved transcript keeps only stubs.
func TestTheTextOnScreenIsLiveOnlyAndTheTranscriptKeepsStubs(t *testing.T) {
	f, backend, id := askedToReadTheScreen(t)
	if err := f.answerWaiting(id, true); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(id)
	if requests := backend.Requests(); len(requests) < 2 || !strings.Contains(requests[1], screenCanary) {
		t.Fatal("the model did not read the window's text in the turn that read it")
	}
	saved := f.savedTranscript()
	if strings.Contains(saved, screenCanary) || strings.Contains(saved, windowTitleCanary) || !strings.Contains(saved, privateResultStub) {
		t.Fatalf("the saved transcript holds the window's text or title, or no stub: %s", saved)
	}
}
