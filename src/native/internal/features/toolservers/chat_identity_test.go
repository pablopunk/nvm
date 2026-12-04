package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// TestTheSchemaTheModelSeesIsScrubbedButValidationUsesTheOriginal: a schema that holds the lent credential reaches the
// catalog with the mark in its place, and arguments are still checked against the schema the server listed.
func TestTheSchemaTheModelSeesIsScrubbedButValidationUsesTheOriginal(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.storeToken(h.approve("echo"), "object")
	h.host.deps.Asker = &allowAll{}
	catalog, err := h.host.CatalogTools(context.Background(), "echo")
	if err != nil {
		t.Fatal(err)
	}
	schema := string(definitionNamed(catalog.Tools, "echo").InputSchema)
	if strings.Contains(schema, "object") || !strings.Contains(schema, redactedMark) {
		t.Fatalf("the model's schema carries the credential: %s", schema)
	}
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	if _, err := h.host.Invoke(context.Background(), chat, refFound(catalog, "echo"), []byte(`[1]`)); !errors.Is(err, ErrInvalidArguments) {
		t.Fatalf("arguments that break the original schema = %v, want ErrInvalidArguments", err)
	}
	if _, err := h.host.Invoke(context.Background(), chat, refFound(catalog, "echo"), []byte(`{}`)); err != nil {
		t.Fatalf("valid arguments = %v", err)
	}
}

// TestARotatedCredentialInvalidatesTheCatalogAndTheTurnsReferences: the known list is bound to the credential
// revision, so after a rotation discovery lists again under the new bindings, and a reference found before is refused.
func TestARotatedCredentialInvalidatesTheCatalogAndTheTurnsReferences(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	plan := h.approve("echo")
	h.storeToken(plan, "t1")
	h.host.deps.Asker = &allowAll{}
	ctx := context.Background()
	before, err := h.host.CatalogTools(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.RotateCredential(plan, tokenSink, tokenReference, []byte("t2")); err != nil {
		t.Fatal(err)
	}
	after, err := h.host.CatalogTools(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	if after.BindingsFingerprint == before.BindingsFingerprint || after.Source() == before.Source() || len(h.programs.Starts()) != 2 {
		t.Fatalf("the catalog survived the rotation: %d starts", len(h.programs.Starts()))
	}
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	if _, err := h.host.Invoke(ctx, chat, refFound(before, "echo"), nil); !errors.Is(err, ErrToolChanged) {
		t.Fatalf("a reference found before the rotation = %v, want ErrToolChanged", err)
	}
}

// TestAToolListChangeRetiresTheCatalogAndDropsTheOldDefinitionsGrant: tools/list_changed retires the generation and
// its known list; a reference to the old definition is refused, and the "Always allow" grant bound to it no longer
// applies, so the changed tool asks again.
func TestAToolListChangeRetiresTheCatalogAndDropsTheOldDefinitionsGrant(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{scope: GrantAlways}
	h.host.deps.Asker = asker
	ctx := context.Background()
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	before, err := h.host.CatalogTools(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.Invoke(ctx, chat, refFound(before, "echo"), nil); err != nil || asker.asked() != 1 {
		t.Fatalf("first call = %v after %d questions", err, asker.asked())
	}
	key := h.generationKey("echo")
	h.echo.redescribeEcho("Echo the arguments, now louder")
	waitUntil(t, "the tool list change retires the catalog", func() bool {
		_, known := h.host.knownToolsOfKey("echo", key)
		return !known
	})
	after, err := h.host.CatalogTools(ctx, "echo")
	if err != nil || definitionNamed(after.Tools, "echo").Description != "Echo the arguments, now louder" {
		t.Fatalf("catalog after the change = %+v, %v", after, err)
	}
	if _, err := h.host.Invoke(ctx, chat, refFound(before, "echo"), nil); !errors.Is(err, ErrToolChanged) {
		t.Fatalf("the old reference = %v, want ErrToolChanged", err)
	}
	if _, err := h.host.Invoke(ctx, chat, refFound(after, "echo"), nil); err != nil || asker.asked() != 2 {
		t.Fatalf("the changed tool = %v after %d questions, want a new question", err, asker.asked())
	}
}

// TestSchemasWithReferenceCyclesOrUnresolvableReferencesAreUnavailable: the local $ref graph is checked before any
// validation; a cycle that never steps into the instance, an unresolvable or dynamic reference, and a remote one are
// refused.
func TestSchemasWithReferenceCyclesOrUnresolvableReferencesAreUnavailable(t *testing.T) {
	cases := map[string]string{
		`{"$ref":"#"}`: "cycle",
		`{"$defs":{"a":{"$ref":"#/$defs/b"},"b":{"$ref":"#/$defs/a"}},"$ref":"#/$defs/a"}`: "cycle",
		`{"$defs":{"a":{"allOf":[{"$ref":"#/$defs/a"}]}},"$ref":"#/$defs/a"}`:              "cycle",
		`{"$ref":"#/$defs/missing"}`:                 "cannot resolve",
		`{"$ref":"#anchor"}`:                         "cannot resolve",
		`{"$dynamicRef":"#meta"}`:                    "dynamic",
		`{"$ref":"https://example.com/schema.json"}`: "another document",
	}
	for schema, want := range cases {
		if reason := inputSchemaUnavailableReason(json.RawMessage(schema)); !strings.Contains(reason, want) {
			t.Errorf("%s: reason %q, want %q", schema, reason, want)
		}
		if err := validateArguments(ToolDefinition{InputSchema: json.RawMessage(schema)}, []byte(`{}`)); !errors.Is(err, ErrToolUnavailable) {
			t.Errorf("%s: validation = %v, want ErrToolUnavailable", schema, err)
		}
	}
	shared := `{"$defs":{"n":{"type":"number"}},"type":"object","properties":{"a":{"$ref":"#/$defs/n"},"b":{"$ref":"#/$defs/n"}}}`
	if reason := inputSchemaUnavailableReason(json.RawMessage(shared)); reason != "" {
		t.Fatalf("a shared, acyclic reference is unavailable: %q", reason)
	}
	if err := validateArguments(ToolDefinition{InputSchema: json.RawMessage(shared)}, []byte(`{"a":"x"}`)); !errors.Is(err, ErrInvalidArguments) {
		t.Fatalf("validation through a shared reference = %v, want ErrInvalidArguments", err)
	}
}

// TestTreeShapedSchemasValidateNestedInstancesWithinTheDepthBound: recursion that steps into the instance, through
// the root or a local definition, is valid; a nested instance validates, a wrong leaf is refused, and an instance deeper
// than the bound is refused before the validator walks it.
func TestTreeShapedSchemasValidateNestedInstancesWithinTheDepthBound(t *testing.T) {
	trees := []string{
		`{"type":"object","properties":{"name":{"type":"string"},"children":{"type":"array","items":{"$ref":"#"}}},"required":["name"]}`,
		`{"$defs":{"node":{"type":"object","properties":{"name":{"type":"string"},"children":{"type":"array","items":{"$ref":"#/$defs/node"}}},"required":["name"]}},"$ref":"#/$defs/node"}`,
	}
	nested := `{"name":"root","children":[{"name":"a","children":[{"name":"b","children":[]}]}]}`
	wrongLeaf := `{"name":"root","children":[{"name":"a","children":[{"children":[]}]}]}`
	for _, schema := range trees {
		tool := ToolDefinition{InputSchema: json.RawMessage(schema)}
		if reason := inputSchemaUnavailableReason(tool.InputSchema); reason != "" {
			t.Fatalf("%s is unavailable: %q", schema, reason)
		}
		if err := validateArguments(tool, []byte(nested)); err != nil {
			t.Fatalf("%s: nested instance = %v", schema, err)
		}
		if err := validateArguments(tool, []byte(wrongLeaf)); !errors.Is(err, ErrInvalidArguments) {
			t.Fatalf("%s: wrong leaf = %v, want ErrInvalidArguments", schema, err)
		}
		deep := strings.Repeat(`{"name":"n","children":[`, 40) + `{"name":"leaf"}` + strings.Repeat(`]}`, 40)
		if err := validateArguments(tool, []byte(deep)); !errors.Is(err, ErrInvalidArguments) || !strings.Contains(err.Error(), "deeper") {
			t.Fatalf("%s: deep instance = %v, want the depth refusal", schema, err)
		}
	}
}

// generationKey is the key of the server's live generation, or "" when none runs.
func (h *hostHarness) generationKey(serverID string) string {
	h.host.mu.Lock()
	defer h.host.mu.Unlock()
	if gen := h.host.generations[serverID]; gen != nil {
		return gen.key
	}
	return ""
}
