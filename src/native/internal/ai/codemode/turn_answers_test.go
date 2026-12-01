package codemode

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// programCallTurn is a model turn that calls run_program with code under the call id.
func programCallTurn(id, code string) agent.ScriptedTurn {
	arguments, _ := json.Marshal(map[string]string{"code": code})
	delta := backend.ToolCallDelta{Index: 0, ID: id, Name: ToolName, ArgumentsDelta: string(arguments)}
	return agent.ScriptedTurn{Chunks: []agent.ModelChunk{{ToolDelta: &delta}}}
}

// A refusal holds for the rest of the turn: a second program that tries the same delete is not asked and deletes nothing.
func TestARefusalInOneProgramHoldsForTheNextProgramOfTheTurn(t *testing.T) {
	f := newFixture(t)
	note := f.note("# Old ideas")
	registry, err := agent.NewRegistry(Tool(f.runner))
	if err != nil {
		t.Fatal(err)
	}
	model := agent.NewScriptedModel(programCallTurn("p1", deleteOld), programCallTurn("p2", deleteOld),
		agent.ScriptedTurn{Chunks: []agent.ModelChunk{{Text: "Okay."}}})
	history := []backend.Message{{Role: backend.RoleUser, Content: backend.TextContent("do it")}}
	turn := agent.Start(context.Background(), agent.Setup{Model: model, Tools: registry, Clock: fake.NewClock()}, history)
	prompts := 0
	events := drive(turn, func(event agent.Event) {
		prompts++
		turn.Decide(event.Call.ID, false)
	})
	if prompts != 1 {
		t.Fatalf("the user was asked %d times; want one question for both programs", prompts)
	}
	if _, found := f.notes.Get(note.ID); !found {
		t.Fatal("a refused delete removed the note")
	}
	var deletes []agent.Event
	for _, event := range ofKind(events, agent.EventToolEnd) {
		if event.Call.Label == "Deleting a note" {
			deletes = append(deletes, event)
		}
	}
	if len(deletes) != 2 || deletes[1].Outcome != "Refused by you earlier" {
		t.Fatalf("the delete rows ended %+v; want the second refused from the first answer", deletes)
	}
}
