package main

import (
	"net/http"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/pi"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func callOf(name string) backend.ToolCall {
	return backend.ToolCall{ID: "c1", Type: "function", Function: backend.ToolFunction{Name: name, Arguments: "{}"}}
}

// The conversation eval runs only the fixture tools: a call that would act on the computer is refused before it asks.
func TestTheConversationEvalRefusesEveryToolButTheFixtures(t *testing.T) {
	policy := fixtureOnlyPolicy{inner: agent.AllowAll{}}
	for _, name := range []string{"open_url", "open_app", "list_apps", "copy_text", "read_file", "run_program", "read_screen"} {
		if policy.Decide(callOf(name), agent.Tool{}).Allow {
			t.Errorf("%s was allowed", name)
		}
	}
	for name := range fixtureToolNames {
		if !policy.Decide(callOf(name), agent.Tool{}).Allow {
			t.Errorf("the fixture tool %s was refused", name)
		}
	}
}

// The fixture tools run over fake ports: the shell they get records instead of opening anything.
func TestTheFixtureToolsRunOverAFakeShell(t *testing.T) {
	set, err := fixtureTools(fake.NewFS())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := set.Tools.Lookup("read_clipboard"); !ok {
		t.Fatal("read_clipboard is missing")
	}
}

// A follow-up case passes only when its turns went with the earlier tier's role and then its own.
func TestAFollowUpMustSendBothRoles(t *testing.T) {
	followUp := conversationCase{after: &earlierTurn{tier: chat.TierFast}}
	want := followUp.rolesFor(chat.TierSmart)
	if !sentRoles([]string{"fast", "fast", "smart", "smart"}, want) {
		t.Fatal("a fast turn then a smart turn failed")
	}
	for _, sent := range [][]string{{"smart", "smart"}, {"fast", "fast"}, {"smart", "fast"}, nil} {
		if sentRoles(sent, want) {
			t.Errorf("%v passed as fast then smart", sent)
		}
	}
}

// Each tier of a chat gets its own pi engine, so a tier change reaches the model with the new role.
func TestEachTierGetsItsOwnEngine(t *testing.T) {
	made := map[chat.Tier]int{}
	h := &conversationHarness{engines: map[chat.Tier]agent.Engine{}, newPi: func(tier chat.Tier) agent.Engine {
		made[tier]++
		return pi.New(pi.Options{Role: string(tier)})
	}}
	fast := h.engineOf(chat.Chat{Tier: chat.TierFast})
	smart := h.engineOf(chat.Chat{Tier: chat.TierSmart})
	again := h.engineOf(chat.Chat{Tier: chat.TierFast})
	if fast == smart || again != fast || made[chat.TierFast] != 1 || made[chat.TierSmart] != 1 {
		t.Fatalf("engines: fast %p, smart %p, again %p, made %v", fast, smart, again, made)
	}
}

// The role recorder notes the role of each chat request the client sends, and only those.
func TestTheRoleRecorderNotesChatRequests(t *testing.T) {
	transport := fake.NewHTTP()
	transport.Handle(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	roles := &roleRecorder{inner: transport}
	chatRequest, _ := http.NewRequest(http.MethodPost, "https://api.nvm.fyi/api/v1/chat/completions", nil)
	chatRequest.Header.Set(backend.RoleHeader, "smart")
	lookup, _ := http.NewRequest(http.MethodGet, "https://api.nvm.fyi/api/v1/active-model?model=fast", nil)
	lookup.Header.Set(backend.RoleHeader, "fast")
	for _, request := range []*http.Request{chatRequest, lookup} {
		if response, err := roles.Do(request); err == nil {
			_ = response.Body.Close()
		}
	}
	if got := roles.take(); len(got) != 1 || got[0] != "smart" {
		t.Fatalf("roles = %v, want [smart]", got)
	}
}
