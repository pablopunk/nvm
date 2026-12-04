package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestDecideFollowsTheInvocationPolicyTable(t *testing.T) {
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	code := Caller{Kind: CallerCodeMode, ChatID: "c1", UserPresent: true}
	extension := Caller{Kind: CallerExtension, ID: "acme.tools", UserPresent: true}
	background := Caller{Kind: CallerBackground, ID: "job-1"}
	private := func(c Caller) Caller { c.PrivateData = true; return c }
	cases := []struct {
		name    string
		caller  Caller
		granted bool
		want    Outcome
	}{
		{"chat, no grant", chat, false, OutcomeAsk},
		{"code mode, no grant", code, false, OutcomeAsk},
		{"chat, granted", chat, true, OutcomeRun},
		{"chat, private, granted", private(chat), true, OutcomeAskDisclosure},
		{"code mode, private, no grant", private(code), false, OutcomeAskDisclosure},
		{"extension, no grant", extension, false, OutcomeRefuse},
		{"extension, granted", extension, true, OutcomeRun},
		{"extension, private, granted", private(extension), true, OutcomeRefuse},
		{"background, no grant", background, false, OutcomeRefuse},
		{"background, granted", background, true, OutcomeRun},
		{"background, private, granted", private(background), true, OutcomeRefuse},
	}
	for _, c := range cases {
		decision := Decide(c.caller, c.granted)
		if decision.Outcome != c.want {
			t.Errorf("%s: %s, want %s", c.name, decision.Outcome, c.want)
		}
		if decision.Outcome == OutcomeAskDisclosure && len(decision.Scopes) != 0 {
			t.Errorf("%s: a disclosure approval offers lasting scopes %v", c.name, decision.Scopes)
		}
	}
	if got := Decide(chat, false).Scopes; !reflect.DeepEqual(got, []GrantScope{GrantForChat, GrantAlways}) {
		t.Errorf("chat scopes = %v", got)
	}
}

// TestFingerprintChangeDropsGrants: a grant binds the launch fingerprint, the bindings and the tool definition, so a
// replaced program, a rebound credential or a changed tool asks again.
func TestFingerprintChangeDropsGrants(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	background := Caller{Kind: CallerBackground, ID: "job-1"}
	ref := ToolRef{ServerID: "echo", Tool: "echo"}
	if _, err := h.host.Invoke(ctx, background, ref, nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("background without a grant = %v, want ErrCallRefused", err)
	}
	started, err := h.host.Start(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	tool, _ := started.Tool("echo")
	grant := grantContext{serverID: "echo", tool: tool, launchFingerprint: started.LaunchFingerprint, bindingsFingerprint: started.BindingsFingerprint}
	addGrant(h.ledger, grant, background, GrantAlways)
	if _, err := h.host.Invoke(ctx, background, ref, nil); err != nil {
		t.Fatalf("background with a grant = %v", err)
	}
	other := Caller{Kind: CallerBackground, ID: "job-2"}
	if _, err := h.host.Invoke(ctx, other, ref, nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("another job used job-1's grant: %v", err)
	}
	changedTool := tool
	changedTool.Description = "Now also deletes files"
	if grantApplies(h.ledger.Grants("echo")[0], grantContext{serverID: "echo", tool: changedTool, launchFingerprint: started.LaunchFingerprint, bindingsFingerprint: started.BindingsFingerprint}, background) {
		t.Fatal("a grant survived a tool definition change")
	}
	h.programs.Replace(echoProgram)
	replaced := h.plan("echo")
	ApproveLaunch(h.ledger, replaced, ApprovedInPalette)
	if err := BindCredential(h.ledger, h.keychain, replaced, tokenSink, tokenReference); err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.Invoke(ctx, background, ref, nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("background after the program changed = %v, want ErrCallRefused (grant dropped)", err)
	}
}

func TestInteractiveGrantScopes(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{scope: GrantForChat}
	h.host.deps.Asker = asker
	ctx := context.Background()
	ref := ToolRef{ServerID: "echo", Tool: "echo"}
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	codeInSameChat := Caller{Kind: CallerCodeMode, ChatID: "c1", UserPresent: true}
	for _, caller := range []Caller{chat, codeInSameChat, chat} {
		if _, err := h.host.Invoke(ctx, caller, ref, json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	if asker.asked() != 1 {
		t.Fatalf("asked %d times, want once for the chat", asker.asked())
	}
	if _, err := h.host.Invoke(ctx, Caller{Kind: CallerChat, ChatID: "c2", UserPresent: true}, ref, nil); err != nil {
		t.Fatal(err)
	}
	if asker.asked() != 2 {
		t.Fatal("a grant for one chat applied to another")
	}
	privateTurn := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true, PrivateData: true}
	if _, err := h.host.Invoke(ctx, privateTurn, ref, nil); err != nil {
		t.Fatal(err)
	}
	last := asker.questions[len(asker.questions)-1]
	if last.Decision.Outcome != OutcomeAskDisclosure || len(h.ledger.Grants("echo")) != 2 {
		t.Fatalf("private turn question = %+v, grants = %d; want a one-shot disclosure that stores nothing", last.Decision, len(h.ledger.Grants("echo")))
	}
}
