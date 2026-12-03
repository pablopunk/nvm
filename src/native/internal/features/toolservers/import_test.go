package toolservers

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const claudeDesktopSource = `{"mcpServers": {
	"GitHub Tools": {"command": "echo-mcp", "env": {"GITHUB_TOKEN": "ghp_literal", "MODE": "x"}},
	"github_tools": {"command": "echo-mcp"},
	"echo": {"command": "echo-mcp", "env": {"ECHO_TOKEN": "${secret:token}"}},
	"Linear": {"type": "http", "url": "https://mcp.linear.app/mcp", "headers": {"Authorization": "Bearer lin_literal"}},
	"Missing": {"command": "not-installed"}
}, "otherSetting": true}`

func TestImportPreviewSlugsIDsAndMovesLiteralSecrets(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	existing, _ := h.file.Read()
	preview, err := PreviewImport(context.Background(), h.programs, ImportClaudeDesktop, []byte(claudeDesktopSource), existing)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]ImportedServer{}
	for _, server := range preview.Servers {
		ids[server.SourceKey] = server
	}
	if ids["GitHub Tools"].ID != "github-tools" || ids["github_tools"].ID != "github-tools-2" || ids["echo"].ID != "echo-2" || ids["Linear"].ID != "linear" {
		t.Fatalf("ids = %+v", preview.Servers)
	}
	github := ids["GitHub Tools"]
	if len(github.MovedSecrets) != 1 || !strings.HasPrefix(github.MovedSecrets[0].Slot, "github-token-") ||
		github.Config.Env["GITHUB_TOKEN"] != "${secret:"+github.MovedSecrets[0].Slot+"}" || github.Config.Env["MODE"] != "x" {
		t.Fatalf("github = %+v", github)
	}
	if github.Plan == nil || len(github.NeedsValues) != 0 {
		t.Fatalf("github plan = %+v, needs %v", github.Plan, github.NeedsValues)
	}
	if echo := ids["echo"]; len(echo.NeedsValues) != 1 || echo.NeedsValues[0] != tokenReference {
		t.Fatalf("echo needs = %v, want the token slot", echo.NeedsValues)
	}
	if linear := ids["Linear"]; !strings.HasPrefix(linear.Config.Headers["Authorization"], "${secret:authorization-") || linear.Plan == nil {
		t.Fatalf("linear = %+v", linear)
	}
	if missing := ids["Missing"]; missing.Plan != nil || missing.PlanError == "" {
		t.Fatalf("missing program = %+v, want a plan error", missing)
	}
	for _, server := range preview.Servers {
		if strings.Contains(string(server.entry), "_literal") {
			t.Fatalf("a literal secret stayed in the entry of %s", server.ID)
		}
	}
}

func TestSaveImportWritesConfigKeychainAndApprovals(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	existing, _ := h.file.Read()
	preview, err := PreviewImport(ctx, h.programs, ImportClaudeDesktop, []byte(claudeDesktopSource), existing)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.SaveImport(ctx, preview); err != nil {
		t.Fatal(err)
	}
	data, _ := h.files.ReadFile(testConfigPath)
	if strings.Contains(string(data), "_literal") || !strings.Contains(string(data), "x-top-level") || !strings.Contains(string(data), `"github-tools-2"`) {
		t.Fatalf("mcp.json = %s", data)
	}
	if item, err := readCredentialItem(h.keychain, "github-tools/"+movedSlot(t, preview, "github-tools")); err != nil || item.Value != "ghp_literal" {
		t.Fatalf("keychain = %+v, %v", item, err)
	}
	if _, err := h.host.Start(ctx, "github-tools"); err != nil {
		t.Fatalf("imported server with a moved secret did not start: %v", err)
	}
	if env := h.programs.Starts()[0].Env; env["GITHUB_TOKEN"] != "ghp_literal" {
		t.Fatalf("env = %v", env)
	}
	if _, ok := h.ledger.LaunchApproval("missing"); ok {
		t.Fatal("a server without a plan was approved")
	}
	if err := h.host.SaveImport(ctx, preview); err != nil {
		t.Fatalf("saving the same preview again = %v, want it to complete", err)
	}
}

// movedSlot is the slot the preview moved a server's only literal secret to.
func movedSlot(t *testing.T, preview ImportPreview, serverID string) string {
	t.Helper()
	for _, server := range preview.Servers {
		if server.ID == serverID && len(server.MovedSecrets) == 1 {
			return server.MovedSecrets[0].Slot
		}
	}
	t.Fatalf("no single moved secret for %q", serverID)
	return ""
}

func TestImportSourcesInvalidMissingAndVSCode(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	if _, err := PreviewImport(ctx, h.programs, ImportCursor, []byte(`{"mcpServers": `), Config{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("invalid source = %v", err)
	}
	if _, present, err := ReadImportSource(h.files, "/home/acme/.cursor/mcp.json"); present || err != nil {
		t.Fatalf("missing source: present %v, %v", present, err)
	}
	h.files.Seed("/home/acme/.vscode/mcp.json", []byte(`{"servers": {"Echo": {"type": "stdio", "command": "echo-mcp"}}}`))
	data, present, err := ReadImportSource(h.files, "/home/acme/.vscode/mcp.json")
	if !present || err != nil {
		t.Fatal(err)
	}
	preview, err := PreviewImport(ctx, h.programs, ImportVSCode, data, Config{})
	if err != nil || len(preview.Servers) != 1 || preview.Servers[0].ID != "echo" {
		t.Fatalf("vscode preview = %+v, %v", preview, err)
	}
}

func TestSlugServerID(t *testing.T) {
	cases := map[string]string{
		"GitHub Tools":                         "github-tools",
		"--a__b--":                             "a-b",
		"!!!":                                  "server",
		"a-very-long-server-name-that-goes-on": "a-very-long-server-name",
	}
	for key, want := range cases {
		if got := SlugServerID(key); got != want {
			t.Errorf("SlugServerID(%q) = %q, want %q", key, got, want)
		}
	}
	taken := map[string]bool{"a-very-long-server-name": true, "x": true, "x-2": true}
	if got := uniqueServerID("a-very-long-server-name", taken); got != "a-very-long-server-nam-2" || len(got) > maxServerIDLength {
		t.Errorf("long collision = %q", got)
	}
	if got := uniqueServerID("x", taken); got != "x-3" {
		t.Errorf("collision = %q", got)
	}
}

func TestInputSchemaBounds(t *testing.T) {
	deep := strings.Repeat(`{"a":`, 40) + "1" + strings.Repeat("}", 40)
	cases := map[string]bool{
		`{"type":"object"}`:                          true,
		`{"$ref":"#/$defs/x","$defs":{"x":{}}}`:      true,
		`{"$ref":"https://example.com/schema.json"}`: false,
		deep: false,
		`{"d":"` + strings.Repeat("x", 70<<10) + `"}`: false,
	}
	for schema, ok := range cases {
		reason := inputSchemaUnavailableReason([]byte(schema))
		if (reason == "") != ok {
			t.Errorf("schema %.40s: reason %q", schema, reason)
		}
	}
}

// TestImportMovesLiteralsUnderEveryCaseVariantIntoDistinctSlots: the parser reads "Env" as env, so the import does
// too, and two names that slug alike get two slots instead of one overwriting the other.
func TestImportMovesLiteralsUnderEveryCaseVariantIntoDistinctSlots(t *testing.T) {
	h := newHostHarness(t, `{}`)
	source := `{"mcpServers": {"x": {"command": "echo-mcp",
		"Env": {"A_B_TOKEN": "first", "A-B_TOKEN": "second", "C_TOKEN": "${secret:a-b-token-2}"}}}}`
	preview, err := PreviewImport(context.Background(), h.programs, ImportClaudeDesktop, []byte(source), Config{})
	if err != nil {
		t.Fatal(err)
	}
	server := preview.Servers[0]
	if strings.Contains(string(server.entry), "first") || strings.Contains(string(server.entry), "second") {
		t.Fatalf("a literal stayed under Env: %s", server.entry)
	}
	slots := map[string]string{}
	for _, secret := range server.MovedSecrets {
		if previous, taken := slots[secret.Slot]; taken {
			t.Fatalf("slot %q holds both %q and %q", secret.Slot, previous, secret.value)
		}
		slots[secret.Slot] = secret.value
	}
	if len(slots) != 2 || slots["a-b-token-2"] != "" {
		t.Fatalf("slots = %v, want two distinct slots that avoid the one already referenced", slots)
	}
	if server.Config.Env["A_B_TOKEN"] == server.Config.Env["A-B_TOKEN"] {
		t.Fatalf("both variables point at one slot: %v", server.Config.Env)
	}
}

// failingSetKeychain fails the nth Set and passes every other call through.
type failingSetKeychain struct {
	*fake.Keychain
	sets   int
	failAt int
}

func (k *failingSetKeychain) Set(service, account string, value []byte) error {
	k.sets++
	if k.sets == k.failAt {
		return errors.New("keychain locked")
	}
	return k.Keychain.Set(service, account, value)
}

// TestSaveImportFailingOnTheSecondServerCanBeRetried: secrets go to the keychain before mcp.json is written, so a
// keychain failure leaves nothing half saved and the same preview saves on retry.
func TestSaveImportFailingOnTheSecondServerCanBeRetried(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	source := `{"mcpServers": {
		"one": {"command": "echo-mcp", "env": {"ONE_TOKEN": "1"}},
		"two": {"command": "echo-mcp", "env": {"TWO_TOKEN": "2"}}}}`
	preview, err := PreviewImport(ctx, h.programs, ImportClaudeDesktop, []byte(source), Config{})
	if err != nil {
		t.Fatal(err)
	}
	keychain := &failingSetKeychain{Keychain: h.keychain, failAt: 2}
	h.host.deps.Keychain = keychain
	if err := h.host.SaveImport(ctx, preview); err == nil {
		t.Fatal("the save succeeded despite the keychain failure")
	}
	if config, _ := h.file.Read(); len(config.Servers) != 0 {
		t.Fatalf("mcp.json was written before the secrets were stored: %+v", config.Servers)
	}
	if err := h.host.SaveImport(ctx, preview); err != nil {
		t.Fatalf("retry = %v", err)
	}
	if item, err := readCredentialItem(h.keychain, "two/"+movedSlot(t, preview, "two")); err != nil || item.Value != "2" {
		t.Fatalf("second secret = %+v, %v", item, err)
	}
	if _, err := h.host.Start(ctx, "two"); err != nil {
		t.Fatalf("retried import did not start: %v", err)
	}
}

func TestConfigReadsAreBoundedAndRegularOnly(t *testing.T) {
	files := fake.NewFS()
	if err := files.MkdirAll("/home/acme/.cursor/mcp.json", 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadImportSource(files, "/home/acme/.cursor/mcp.json"); !errors.Is(err, ErrConfigNotRegular) {
		t.Fatalf("folder source = %v, want ErrConfigNotRegular", err)
	}
	files.Seed(testConfigPath, []byte(`{"x":"`+strings.Repeat("a", MaxConfigBytes)+`"}`))
	if _, err := OpenConfigFile(files, testConfigPath).Read(); !errors.Is(err, ErrConfigTooLarge) {
		t.Fatalf("large mcp.json = %v, want ErrConfigTooLarge", err)
	}
}

// TestAStdioHeaderSecretIsMovedButNeverBoundAndSavingTwiceIsHarmless: a transport that ignores headers still gets its
// literal moved out of mcp.json; nothing tries to bind it, and saving the same preview again completes instead of
// reporting a conflict with itself.
func TestAStdioHeaderSecretIsMovedButNeverBoundAndSavingTwiceIsHarmless(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	source := `{"mcpServers": {"local": {"command": "echo-mcp", "headers": {"Authorization": "Bearer literal"}}}}`
	preview, err := PreviewImport(ctx, h.programs, ImportClaudeDesktop, []byte(source), Config{})
	if err != nil {
		t.Fatal(err)
	}
	for attempt := range 2 {
		if err := h.host.SaveImport(ctx, preview); err != nil {
			t.Fatalf("save %d = %v", attempt+1, err)
		}
	}
	if data, _ := h.files.ReadFile(testConfigPath); strings.Contains(string(data), "literal") {
		t.Fatalf("the literal stayed in mcp.json: %s", data)
	}
	if _, err := h.host.Start(ctx, "local"); err != nil {
		t.Fatalf("the imported server did not start: %v", err)
	}
}

// TestConcurrentPreviewsStageTheirOwnSecrets: the losing save of two previews of the same source is stale and leaves
// the winner's secret as the winner stored it.
func TestConcurrentPreviewsStageTheirOwnSecrets(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	first, err := PreviewImport(ctx, h.programs, ImportClaudeDesktop, []byte(`{"mcpServers": {"gh": {"command": "echo-mcp", "env": {"GH_TOKEN": "first"}}}}`), Config{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := PreviewImport(ctx, h.programs, ImportCursor, []byte(`{"mcpServers": {"gh": {"command": "echo-mcp", "env": {"GH_TOKEN": "second"}}}}`), Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.SaveImport(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := h.host.SaveImport(ctx, second); !errors.Is(err, ErrImportStale) {
		t.Fatalf("second save = %v, want ErrImportStale", err)
	}
	if item, err := readCredentialItem(h.keychain, "gh/"+movedSlot(t, first, "gh")); err != nil || item.Value != "first" {
		t.Fatalf("winner's secret = %+v, %v", item, err)
	}
}

func TestConfigUpdateNeverWritesAFileReadWouldRefuse(t *testing.T) {
	files := fake.NewFS()
	files.Seed(testConfigPath, []byte(echoConfig))
	file := OpenConfigFile(files, testConfigPath)
	err := file.Update(func(editor *ConfigEditor) error {
		return editor.SetField("echo", "x-blob", strings.Repeat("a", MaxConfigBytes))
	})
	if !errors.Is(err, ErrConfigTooLarge) {
		t.Fatalf("oversized update = %v, want ErrConfigTooLarge", err)
	}
	if data, _ := files.ReadFile(testConfigPath); string(data) != echoConfig {
		t.Fatal("the oversized document was written")
	}
}

// TestARetriedImportNeverOverwritesARotatedSecret: once the journal shows a secret as moved, saving the preview again
// leaves the server's item alone, even after the user rotated it.
func TestARetriedImportNeverOverwritesARotatedSecret(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	preview, err := PreviewImport(ctx, h.programs, ImportClaudeDesktop, []byte(`{"mcpServers": {"gh": {"command": "echo-mcp", "env": {"GH_TOKEN": "imported"}}}}`), Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.SaveImport(ctx, preview); err != nil {
		t.Fatal(err)
	}
	slot := movedSlot(t, preview, "gh")
	plan := h.plan("gh")
	if err := h.host.RotateCredential(plan, Sink{Kind: SinkEnv, Name: "GH_TOKEN"}, Reference{Kind: ReferenceSecret, Name: slot}, []byte("rotated")); err != nil {
		t.Fatal(err)
	}
	if err := h.host.SaveImport(ctx, preview); err != nil {
		t.Fatalf("retry = %v", err)
	}
	if item, err := readCredentialItem(h.keychain, "gh/"+slot); err != nil || item.Value != "rotated" {
		t.Fatalf("item after the retry = %+v, %v; want the rotated value kept", item, err)
	}
}

// TestImportValidatesSinksAndSizeBeforeAnyWrite: an invalid header name or a document Read would refuse stops the
// save before the keychain or mcp.json changes.
func TestImportValidatesSinksAndSizeBeforeAnyWrite(t *testing.T) {
	sources := map[string]error{
		`{"mcpServers": {"bad": {"type": "http", "url": "https://mcp.example.com/mcp", "headers": {"Bad Header-Token": "literal"}}}}`:                ErrInvalidConfig,
		`{"mcpServers": {"plain": {"type": "http", "url": "https://mcp.example.com/mcp", "headers": {"X Team": "core", "Api-Token": "literal"}}}}`:   ErrInvalidConfig,
		`{"mcpServers": {"big": {"command": "echo-mcp", "env": {"BIG_TOKEN": "literal"}, "args": ["` + strings.Repeat("a", MaxConfigBytes) + `"]}}}`: ErrConfigTooLarge,
	}
	for source, want := range sources {
		h := newHostHarness(t, `{}`)
		ctx := context.Background()
		preview, err := PreviewImport(ctx, h.programs, ImportPasted, []byte(source), Config{})
		if err != nil {
			t.Fatal(err)
		}
		if err := h.host.SaveImport(ctx, preview); !errors.Is(err, want) {
			t.Fatalf("save = %v, want %v", err, want)
		}
		if data, _ := h.files.ReadFile(testConfigPath); string(data) != `{}` {
			t.Fatalf("mcp.json changed: %.80s", data)
		}
		if _, err := h.keychain.Get(KeychainService, stagedAccount(preview.nonce, preview.Servers[0].ID, preview.Servers[0].MovedSecrets[0].reference())); err == nil {
			t.Fatal("a secret was staged before validation")
		}
	}
}

// TestAnImportRetryLeavesASecretRotatedAfterAFailedPromotion: the promotion fails after mcp.json was written; the user
// then sets the secret; the retry sees that the item is no longer what it was before the commit and keeps the user's
// value.
func TestAnImportRetryLeavesASecretRotatedAfterAFailedPromotion(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	preview, err := PreviewImport(ctx, h.programs, ImportClaudeDesktop, []byte(`{"mcpServers": {"gh": {"command": "echo-mcp", "env": {"GH_TOKEN": "imported"}}}}`), Config{})
	if err != nil {
		t.Fatal(err)
	}
	h.host.deps.Keychain = &failingSetKeychain{Keychain: h.keychain, failAt: 2}
	if err := h.host.SaveImport(ctx, preview); err == nil {
		t.Fatal("the promotion did not fail")
	}
	slot := movedSlot(t, preview, "gh")
	if err := StoreCredential(h.keychain, h.ledger, h.plan("gh"), Sink{Kind: SinkEnv, Name: "GH_TOKEN"}, Reference{Kind: ReferenceSecret, Name: slot}, []byte("set-by-user")); err != nil {
		t.Fatal(err)
	}
	h.host.deps.Keychain = h.keychain
	if err := h.host.SaveImport(ctx, preview); err != nil {
		t.Fatalf("retry = %v", err)
	}
	if item, err := readCredentialItem(h.keychain, "gh/"+slot); err != nil || item.Value != "set-by-user" {
		t.Fatalf("item after the retry = %+v, %v; want the user's value kept", item, err)
	}
}

// TestTwoSpellingsOfOneFieldAreRefused: "Headers" and "headers" would decode to one value but be written as both, so
// the import, and mcp.json itself, refuse the entry instead of checking one and persisting the other.
func TestTwoSpellingsOfOneFieldAreRefused(t *testing.T) {
	h := newHostHarness(t, `{}`)
	source := `{"mcpServers": {"x": {"type": "http", "url": "https://mcp.example.com/mcp", "Headers": {"X Team": "core"}, "headers": null}}}`
	if _, err := PreviewImport(context.Background(), h.programs, ImportPasted, []byte(source), Config{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("import preview = %v, want ErrInvalidConfig", err)
	}
	if _, err := ParseConfig([]byte(source)); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("mcp.json parse = %v, want ErrInvalidConfig", err)
	}
	if data, _ := h.files.ReadFile(testConfigPath); string(data) != `{}` {
		t.Fatalf("mcp.json changed: %s", data)
	}
}
