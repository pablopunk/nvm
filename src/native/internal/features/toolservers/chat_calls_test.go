package toolservers

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestInvokeScrubsTheAnswerAndTheQuestionOfTheLentCredential: a server that echoes the credential it was lent, or whose
// description happens to hold it, never brings it to the caller: the answer, the question and the catalog show the mark.
func TestInvokeScrubsTheAnswerAndTheQuestionOfTheLentCredential(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.storeToken(h.approve("echo"), "arguments")
	asker := &allowAll{}
	h.host.deps.Asker = asker
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	result, err := h.host.Invoke(context.Background(), chat, ToolRef{ServerID: "echo", Tool: "echo"}, []byte(`{"n":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if content := string(result.Content); strings.Contains(content, "arguments") || !strings.Contains(content, redactedMark) {
		t.Fatalf("the answer carries the credential: %s", content)
	}
	if asker.asked() != 1 || asker.questions[0].Tool.Description != "Echo the "+redactedMark {
		t.Fatalf("questions = %+v, want one with the scrubbed description", asker.questions)
	}
	catalog, err := h.host.CatalogTools(context.Background(), "echo")
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range catalog.Tools {
		if strings.Contains(tool.Description, "arguments") {
			t.Fatalf("the catalog carries the credential: %+v", tool)
		}
	}
}

// TestScrubJSONKeepsTheStructureOfAnAnswerWhateverTheCredential: a one-letter credential that also spells a key of
// the answer is replaced inside strings only, so the answer stays one JSON document.
func TestScrubJSONKeepsTheStructureOfAnAnswerWhateverTheCredential(t *testing.T) {
	scrubbed := scrubJSON([]byte(`[{"type":"text","text":"e and more","n":12.5}]`), []string{"e"})
	want := `[{"n":12.5,"t[redacted]xt":"[redacted] and mor[redacted]","typ[redacted]":"t[redacted]xt"}]`
	if string(scrubbed) != want {
		t.Fatalf("scrubbed = %s, want %s", scrubbed, want)
	}
	if scrubJSON([]byte(`{"broken"`), []string{"e"}) != nil {
		t.Fatal("an unreadable answer was passed on")
	}
}

// TestCatalogToolsStartsOnlyApprovedServersAndThenReusesTheList: discovery refuses a server without its launch
// approval and starts nothing; an approved one starts once, and the next turn's catalog comes from its known list.
func TestCatalogToolsStartsOnlyApprovedServersAndThenReusesTheList(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	if _, err := h.host.CatalogTools(ctx, "echo"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("CatalogTools before approval = %v, want ErrNotApproved", err)
	}
	if len(h.programs.Starts()) != 0 {
		t.Fatal("discovery started a server that is not approved")
	}
	h.readyEcho()
	catalog, err := h.host.CatalogTools(ctx, "echo")
	if err != nil || len(catalog.Tools) == 0 {
		t.Fatalf("CatalogTools = %v, %v", catalog, err)
	}
	h.host.Retire("echo")
	if _, err := h.host.CatalogTools(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	if starts := len(h.programs.Starts()); starts != 1 {
		t.Fatalf("starts = %d, want the known list reused", starts)
	}
}

// TestACallOnADefinitionThatChangedSinceItWasFoundIsRefused: the caller names the definition it found; another one
// refuses the call before anyone is asked.
func TestACallOnADefinitionThatChangedSinceItWasFoundIsRefused(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{}
	h.host.deps.Asker = asker
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	stale := ToolRef{ServerID: "echo", Tool: "echo", Fingerprint: "an-older-definition"}
	if _, err := h.host.Invoke(context.Background(), chat, stale, nil); !errors.Is(err, ErrToolChanged) {
		t.Fatalf("Invoke = %v, want ErrToolChanged", err)
	}
	if asker.asked() != 0 {
		t.Fatal("a stale call was asked")
	}
	catalog, err := h.host.CatalogTools(context.Background(), "echo")
	if err != nil {
		t.Fatal(err)
	}
	current := refFound(catalog, "echo")
	if _, err := h.host.Invoke(context.Background(), chat, current, nil); err != nil {
		t.Fatalf("Invoke with the found definition = %v", err)
	}
}

// TestAnAlwaysGrantRunsLaterChatCallsUnaskedButNeverAPrivateTurns: "Always allow this tool" stores a grant, later chat
// calls of that tool run without a question, and a turn that read private data still gets the one-shot disclosure
// question.
func TestAnAlwaysGrantRunsLaterChatCallsUnaskedButNeverAPrivateTurns(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{scope: GrantAlways}
	h.host.deps.Asker = asker
	ctx := context.Background()
	ref := ToolRef{ServerID: "echo", Tool: "echo"}
	for _, chatID := range []string{"c1", "c2"} {
		if _, err := h.host.Invoke(ctx, Caller{Kind: CallerChat, ChatID: chatID, UserPresent: true}, ref, nil); err != nil {
			t.Fatal(err)
		}
	}
	if asker.asked() != 1 {
		t.Fatalf("asked %d times, want once before the grant", asker.asked())
	}
	private := Caller{Kind: CallerChat, ChatID: "c2", UserPresent: true, PrivateData: true}
	if _, err := h.host.Invoke(ctx, private, ref, nil); err != nil {
		t.Fatal(err)
	}
	if asker.asked() != 2 || asker.questions[1].Decision.Outcome != OutcomeAskDisclosure {
		t.Fatalf("questions = %+v, want a disclosure question in the private turn", asker.questions)
	}
}

// TestArgumentsThatBreakTheSchemaAreRefusedBeforeTheQuestion: the host checks the arguments against the tool's input
// schema first, so the user is never asked about a call the server would refuse.
func TestArgumentsThatBreakTheSchemaAreRefusedBeforeTheQuestion(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{}
	h.host.deps.Asker = asker
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	if _, err := h.host.Invoke(context.Background(), chat, ToolRef{ServerID: "echo", Tool: "echo"}, []byte(`[1]`)); !errors.Is(err, ErrInvalidArguments) {
		t.Fatalf("Invoke = %v, want ErrInvalidArguments", err)
	}
	if asker.asked() != 0 || h.echo.calls.Load() != 0 {
		t.Fatal("a call with invalid arguments was asked or ran")
	}
	if _, err := h.host.Invoke(context.Background(), chat, ToolRef{ServerID: "echo", Tool: "echo"}, []byte(`{"n":1}`)); err != nil {
		t.Fatalf("Invoke with valid arguments = %v", err)
	}
}

// refFound is the ref a chat turn makes of the tool name it found in catalog.
func refFound(catalog Catalog, name string) ToolRef {
	return ToolRef{
		ServerID: catalog.ServerID, Tool: name, Fingerprint: definitionNamed(catalog.Tools, name).SourceFingerprint,
		LaunchFingerprint: catalog.LaunchFingerprint, BindingsFingerprint: catalog.BindingsFingerprint,
	}
}

func definitionNamed(tools []ToolDefinition, name string) ToolDefinition {
	for _, tool := range tools {
		if tool.Name == name {
			return tool
		}
	}
	return ToolDefinition{}
}
