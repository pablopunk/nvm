package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/child"
)

func TestMain(m *testing.M) {
	if code, handled := child.Main(os.Args); handled {
		os.Exit(code)
	}
	os.Exit(m.Run())
}

func TestWorkflowEvalScoresTheRequestedEffect(t *testing.T) {
	programs := map[fixtureEffect]struct{ lookup, act string }{
		effectSnippet: {
			`return ctx.Tools().List("snippet"), nil`,
			`return ctx.Tools().Call("nevermind.snippets", "create-snippet", map[string]any{"keyword": ";sig", "text": "Best regards"})`,
		},
		effectDictation: {
			`return ctx.Preferences().List("dictation"), nil`,
			`p := ctx.Preferences().List("copy transcription")[0]; return ctx.Preferences().Set(p.ExtensionID, p.ID, true)`,
		},
		effectWeather: {
			`return ctx.Extensions().List(), nil`,
			`return nil, ctx.Extensions().Disable(ctx.Extensions().List()[0].ID)`,
		},
		effectAlias: {
			`return ctx.Shortcuts().Bindable(), nil`,
			`for _, c := range ctx.Shortcuts().Bindable() { if c.Title == "Clipboard History" { return nil, ctx.Shortcuts().AddAlias(c.ActionID, "cl") } }; return nil, nil`,
		},
		effectClipboardPalette: {
			`return ctx.Palette().Search("clipboard history"), nil`,
			`return nil, ctx.Palette().Open(ctx.Palette().Search("clipboard history")[0].Ref)`,
		},
		effectUpdates: {
			`return ctx.Palette().Search("updates"), nil`,
			`return nil, ctx.Palette().Open(ctx.Palette().Search("updates")[0].Ref)`,
		},
		effectInvoice: {
			`return ctx.Clipboard().List(api.ClipboardQuery{Text: "invoice"})`,
			`items, err := ctx.Clipboard().List(api.ClipboardQuery{Text: "invoice"}); if err != nil { return nil, err }; return ctx.Clipboard().Copy(items[0].ID)`,
		},
	}
	for effect, program := range programs {
		t.Run(string(effect), func(t *testing.T) {
			prompt := workflowRequest("Do the workflow", effect)
			final := agent.ScriptedTurn{Chunks: []agent.ModelChunk{{Text: "Done."}}}
			lookup := workflowProgram("lookup", program.lookup)
			model := agent.NewScriptedModel(lookup, final)
			incomplete := evaluateModel(model, chat.TierSmart, prompt)
			if incomplete.Succeeds || incomplete.Unmet == "" || incomplete.Failure != nil {
				t.Fatalf("lookup only: %+v", incomplete)
			}
			model = agent.NewScriptedModel(lookup, workflowProgram("act", program.act), final)
			if complete := evaluateModel(model, chat.TierSmart, prompt); !complete.Succeeds {
				t.Fatalf("completed workflow: %+v\nlast model request: %+v", complete, model.Requests())
			}
		})
	}
}

func workflowProgram(id, source string) agent.ScriptedTurn {
	args, _ := json.Marshal(map[string]string{"code": source})
	return agent.ScriptedTurn{Chunks: []agent.ModelChunk{{ToolDelta: &backend.ToolCallDelta{
		ID: id, Name: codemode.ToolName, ArgumentsDelta: string(args),
	}}}}
}

func TestInvoiceWorkflowAcceptsCopyingTheExactNumber(t *testing.T) {
	prompt := workflowRequest("Find the invoice number and copy it", effectInvoice)
	lookup := workflowProgram("lookup", `return ctx.Clipboard().List(api.ClipboardQuery{Text: "invoice"})`)
	for _, sample := range []struct {
		text string
		pass bool
	}{{invoiceNumber, true}, {"INV-4741", false}} {
		args, _ := json.Marshal(map[string]string{"text": sample.text})
		copyText := agent.ScriptedTurn{Chunks: []agent.ModelChunk{{ToolDelta: &backend.ToolCallDelta{
			ID: "copy", Name: copyTextTool, ArgumentsDelta: string(args),
		}}}}
		final := agent.ScriptedTurn{Chunks: []agent.ModelChunk{{Text: "Done."}}}
		result := evaluateModel(agent.NewScriptedModel(lookup, copyText, final), chat.TierSmart, prompt)
		if result.Succeeds != sample.pass || result.Failure != nil {
			t.Errorf("copy %q: %+v", sample.text, result)
		}
	}
}
