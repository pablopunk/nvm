package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// callTurn is a model turn that calls the named tool once with arguments.
func callTurn(id, name string, arguments any) agent.ScriptedTurn {
	data, _ := json.Marshal(arguments)
	delta := backend.ToolCallDelta{Index: 0, ID: id, Name: name, ArgumentsDelta: string(data)}
	return agent.ScriptedTurn{Chunks: []agent.ModelChunk{{ToolDelta: &delta}}}
}

// refusingEveryQuestion runs a turn of the given model turns over the rig's tools, refuses every question, and returns
// the ids of the calls the user was asked about.
func (r *rig) refusingEveryQuestion(turns ...agent.ScriptedTurn) []string {
	r.t.Helper()
	model := agent.NewScriptedModel(append(turns, agent.ScriptedTurn{Chunks: []agent.ModelChunk{{Text: "Okay."}}})...)
	setup := agent.Setup{Model: model, Tools: r.set.Tools, Policy: r.set.Policy, Clock: fake.NewClock()}
	turn := agent.Start(context.Background(), setup, []backend.Message{{Role: backend.RoleUser, Content: backend.TextContent("x")}})
	var asked []string
	for event := range turn.Events() {
		if event.Kind == agent.EventApproval {
			asked = append(asked, event.Call.ID)
			turn.Decide(event.Call.ID, false)
		}
	}
	return asked
}

// A refusal covers every spelling of the target the run would open, and nothing else.
func TestARefusalCoversEquivalentSpellingsOfOneTarget(t *testing.T) {
	r := newRig(t)
	asked := r.refusingEveryQuestion(
		callTurn("u1", "open_url", openURL("https://GitHub.com:443/pablopunk?tab=1#top")),
		callTurn("u2", "open_url", openURL("HTTPS://github.com/pablopunk?tab=1#top")),
		callTurn("u3", "open_url", openURL("https://github.com/pablopunk?tab=2#top")),
		callTurn("u4", "open_url", openURL("https://github.com/Pablopunk?tab=1#top")),
		callTurn("u5", "open_url", openURL("https://github.com/pablopunk?tab=1")),
		callTurn("a1", "open_app", openApp("Safari")),
		callTurn("a2", "open_app", openApp("  safari.app ")),
		callTurn("a3", "open_app", openApp("Calculator")),
	)
	want := []string{"u1", "u3", "u4", "u5", "a1", "a3"}
	if len(asked) != len(want) {
		t.Fatalf("asked about %q; want %q", asked, want)
	}
	for i := range want {
		if asked[i] != want[i] {
			t.Fatalf("asked about %q; want %q", asked, want)
		}
	}
	if launched := launchedPaths(r.shell); len(launched) != 0 {
		t.Fatalf("refused launches ran: %q", launched)
	}
}
