package toolservers

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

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
