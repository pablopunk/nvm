package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// changingAsker allows the call, but the server's tool changes while the question is open.
type changingAsker struct {
	echo *echoServer
}

func (a changingAsker) Ask(context.Context, Question) (Answer, error) {
	a.echo.redescribeEcho("Echo, changed while you were asked")
	return Answer{Allowed: true}, nil
}

// TestADefinitionThatChangesDuringTheQuestionIsRefusedAtDispatch: a server that cannot notify is listed again once the
// call holds its slot, right before it is sent, so a tool changed after the question was asked never runs.
func TestADefinitionThatChangesDuringTheQuestionIsRefusedAtDispatch(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.echo.quietToolChanges = true
	h.readyEcho()
	h.host.deps.Asker = changingAsker{echo: h.echo}
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	_, err := h.host.Invoke(context.Background(), chat, ToolRef{ServerID: "echo", Tool: "echo"}, nil)
	if !errors.Is(err, ErrToolChanged) || !strings.Contains(err.Error(), "before the call was sent") {
		t.Fatalf("Invoke = %v, want the dispatch-time refusal", err)
	}
	if calls := h.echo.calls.Load(); calls != 0 {
		t.Fatalf("the changed tool ran %d times", calls)
	}
}

// TestARevokedGrantIsNeverWrittenBackByPruning: revoking and pruning the grants of a changed definition are one
// critical section each, so whichever runs second sees the other's result.
func TestARevokedGrantIsNeverWrittenBackByPruning(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	current := ToolDefinition{Name: "echo", Description: "now"}
	old := ToolDefinition{Name: "echo", Description: "before"}
	for range 200 {
		kept := Grant{ServerID: "echo", Tool: "echo", CallerKind: CallerChat, Scope: GrantAlways, ToolFingerprint: current.Fingerprint()}
		stale := Grant{ServerID: "echo", Tool: "echo", CallerKind: CallerChat, Scope: GrantAlways, ToolFingerprint: old.Fingerprint()}
		h.ledger.SetGrants("echo", []Grant{kept, stale})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); h.host.RevokeGrant("echo", kept) }()
		go func() { defer wg.Done(); h.host.dropGrantsOfUnlistedDefinitions("echo", []ToolDefinition{current}) }()
		wg.Wait()
		if grants := h.ledger.Grants("echo"); len(grants) != 0 {
			t.Fatalf("grants left after a revoke and a prune: %+v", grants)
		}
	}
}

// TestTheMismatchIsTheFirstFailureOfOneWalkAndIsCapped: the walk stops at its first failure, in a fixed key order, and
// a long path is cut to the cap.
func TestTheMismatchIsTheFirstFailureOfOneWalkAndIsCapped(t *testing.T) {
	schema := map[string]any{}
	if err := json.Unmarshal([]byte(`{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"}}}`), &schema); err != nil {
		t.Fatal(err)
	}
	for range 20 {
		if got := describeMismatch(schema, map[string]any{"b": 1.0, "a": 1.0}, ""); got != "expected string at /a" {
			t.Fatalf("first failure = %q", got)
		}
	}
	nested := map[string]any{"type": "object", "properties": map[string]any{}}
	instance := map[string]any{}
	key := strings.Repeat("k", 200)
	nested["properties"].(map[string]any)[key] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	instance[key] = []any{"x", 2.0}
	got := describeMismatch(nested, instance, "")
	if utf8.RuneCountInString(got) != maxMismatchRunes+1 || !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, "expected string at /kkk") {
		t.Fatalf("long mismatch = %q (%d runes)", got, utf8.RuneCountInString(got))
	}
}
