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

// readScreenTool is the real read_screen over a fake window showing the canary.
func readScreenTool(t *testing.T) Toolset {
	t.Helper()
	windows := fake.NewScreenWindows()
	window := platform.ScreenWindow{AppName: "Terminal", PID: 9, Key: "9:12", Title: "build"}
	windows.Show(window)
	recognizer := fake.NewTextRecognizer()
	recognizer.ScriptEvery(platform.TextResult{Text: "error: " + screenCanary})
	reader := ocr.New(ocr.Deps{Text: recognizer, Windows: windows, FS: fake.NewFS(), TempDir: testpath.Abs("tmp")})
	summons := screentext.NewSummons(windows, reader)
	summons.Begin(platform.ScreenWindowHint{App: platform.WindowApp{PID: window.PID}})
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

// The text read_screen returns reaches the model in its turn, and the saved transcript keeps only stubs.
func TestTheTextOnScreenIsLiveOnlyAndTheTranscriptKeepsStubs(t *testing.T) {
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
	if err := f.answerWaiting(chat.ID, true); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if requests := backend.Requests(); len(requests) < 2 || !strings.Contains(requests[1], screenCanary) {
		t.Fatal("the model did not read the window's text in the turn that read it")
	}
	saved, err := f.store.All()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(saved)
	if strings.Contains(string(raw), screenCanary) || !strings.Contains(string(raw), privateResultStub) {
		t.Fatalf("the saved transcript holds the window's text or no stub: %s", raw)
	}
}
