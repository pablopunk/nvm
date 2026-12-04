package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// TestArgumentsAreOneNormalizedPayloadWithoutRepeatedKeys: a key repeated at any depth is refused, since readers
// disagree on which value wins; otherwise the arguments are encoded again with sorted keys.
func TestArgumentsAreOneNormalizedPayloadWithoutRepeatedKeys(t *testing.T) {
	for _, repeated := range []string{`{"a":1,"a":2}`, `{"a":{"b":1,"b":2}}`, `{"a":[{"c":1,"c":1}]}`} {
		if _, err := NormalizeArguments([]byte(repeated)); !errors.Is(err, ErrInvalidArguments) {
			t.Errorf("%s = %v, want ErrInvalidArguments", repeated, err)
		}
	}
	normalized, err := NormalizeArguments([]byte(` {"b": 1, "a": [2, {"d": true, "c": null}]} `))
	if err != nil || string(normalized) != `{"a":[2,{"c":null,"d":true}],"b":1}` {
		t.Fatalf("normalized = %s, %v", normalized, err)
	}
	deep := strings.Repeat(`{"a":`, MaxArgumentDepth+2) + `1` + strings.Repeat(`}`, MaxArgumentDepth+2)
	if _, err := NormalizeArguments([]byte(deep)); !errors.Is(err, ErrInvalidArguments) || !strings.Contains(err.Error(), "deeper") {
		t.Fatalf("deep arguments = %v, want the depth refusal", err)
	}
}

// TestTheQuestionAndTheServerSeeTheSameNormalizedPayload: what the approval row shows is exactly what the server gets.
func TestTheQuestionAndTheServerSeeTheSameNormalizedPayload(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{}
	h.host.deps.Asker = asker
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	result, err := h.host.Invoke(context.Background(), chat, ToolRef{ServerID: "echo", Tool: "echo"}, []byte(`{ "b": 1, "a": 2 }`))
	if err != nil {
		t.Fatal(err)
	}
	if shown := string(asker.questions[0].Arguments); shown != `{"a":2,"b":1}` {
		t.Fatalf("the question shows %s", shown)
	}
	if !strings.Contains(string(result.Content), `{\"a\":2,\"b\":1}`) {
		t.Fatalf("the server got %s", result.Content)
	}
}

// TestThePreCheckRunsOnlyInsideTheSafeSubsetAndSpeaksInHostWords: inside the subset a mismatch is refused with a path
// and a kind, never a schema value; references, pattern properties, nested combinators and large schemas skip the
// pre-check, and the server validates.
func TestThePreCheckRunsOnlyInsideTheSafeSubsetAndSpeaksInHostWords(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"a":{"type":"string","enum":["SECRET-VALUE"]},"b":{"type":"number"}},"required":["a","b"]}`)
	tool := ToolDefinition{InputSchema: schema}
	cases := map[string]string{
		`{"a":"SECRET-VALUE"}`:         "missing required property `b` at /",
		`{"a":1,"b":1}`:                "expected string at /a",
		`{"a":"other","b":1}`:          "the value at / is not allowed by the schema",
		`{"a":"SECRET-VALUE","b":"x"}`: "expected number at /b",
	}
	for arguments, want := range cases {
		err := preCheckArguments(tool, json.RawMessage(arguments))
		if !errors.Is(err, ErrInvalidArguments) || !strings.HasSuffix(err.Error(), want) || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: %v, want %q", arguments, err, want)
		}
	}
	if err := preCheckArguments(tool, json.RawMessage(`{"a":"SECRET-VALUE","b":1}`)); err != nil {
		t.Fatalf("matching arguments = %v", err)
	}
	skipped := []string{
		`{"type":"object","properties":{"child":{"$ref":"#"}},"required":["name"]}`,
		`{"$ref":"#"}`,
		`{"type":"object","patternProperties":{"^x":{"type":"string"}},"required":["name"]}`,
		`{"anyOf":[{"allOf":[{"type":"string"}]}]}`,
		`{"type":"object","required":["name"],"description":"` + strings.Repeat("x", maxPreCheckedSchemaBytes) + `"}`,
	}
	for _, schema := range skipped {
		if err := preCheckArguments(ToolDefinition{InputSchema: json.RawMessage(schema)}, json.RawMessage(`{"other":1}`)); err != nil {
			t.Errorf("%s was pre-checked: %v", schema[:min(len(schema), 60)], err)
		}
	}
}

// TestAHandleIsBoundToTheUnredactedDefinition: the catalog's copy is redacted for the model, and the handle binds the
// hash of the server's own text; a hash of the redacted copy does not match it.
func TestAHandleIsBoundToTheUnredactedDefinition(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.storeToken(h.approve("echo"), "arguments")
	h.host.deps.Asker = &allowAll{}
	catalog, err := h.host.CatalogTools(context.Background(), "echo")
	if err != nil {
		t.Fatal(err)
	}
	redacted := definitionNamed(catalog.Tools, "echo")
	if redacted.SourceFingerprint == redacted.Fingerprint() {
		t.Fatal("the source hash is the redacted copy's")
	}
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	byRedacted := refFound(catalog, "echo")
	byRedacted.Fingerprint = redacted.Fingerprint()
	if _, err := h.host.Invoke(context.Background(), chat, byRedacted, nil); !errors.Is(err, ErrToolChanged) {
		t.Fatalf("a handle bound to the redacted text = %v, want ErrToolChanged", err)
	}
	if _, err := h.host.Invoke(context.Background(), chat, refFound(catalog, "echo"), nil); err != nil {
		t.Fatalf("the handle bound to the source = %v", err)
	}
}

// TestAServerThatCannotNotifyIsListedAgainBeforeTheQuestion: without tools/list_changed the host lists the tools again
// before each call is checked, so a changed definition refuses the old handle and drops the grant bound to it.
func TestAServerThatCannotNotifyIsListedAgainBeforeTheQuestion(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.echo.quietToolChanges = true
	h.readyEcho()
	asker := &allowAll{scope: GrantAlways}
	h.host.deps.Asker = asker
	ctx := context.Background()
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	before, err := h.host.CatalogTools(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.Invoke(ctx, chat, refFound(before, "echo"), nil); err != nil || len(h.ledger.Grants("echo")) != 1 {
		t.Fatalf("first call = %v, grants %v", err, h.ledger.Grants("echo"))
	}
	h.echo.redescribeEcho("Echo, quietly changed")
	if _, err := h.host.Invoke(ctx, chat, refFound(before, "echo"), nil); !errors.Is(err, ErrToolChanged) {
		t.Fatalf("the old handle after a silent change = %v, want ErrToolChanged", err)
	}
	if grants := h.ledger.Grants("echo"); len(grants) != 0 {
		t.Fatalf("grants bound to the old definition survived: %+v", grants)
	}
	after, err := h.host.CatalogTools(ctx, "echo")
	if err != nil || definitionNamed(after.Tools, "echo").Description != "Echo, quietly changed" {
		t.Fatalf("catalog after the refresh = %+v, %v", after, err)
	}
}
