package toolservers

import (
	"context"
	"errors"
	"strings"
	"testing"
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
	if len(github.MovedSecrets) != 1 || github.MovedSecrets[0].Slot != "github-token" || github.Config.Env["GITHUB_TOKEN"] != "${secret:github-token}" || github.Config.Env["MODE"] != "x" {
		t.Fatalf("github = %+v", github)
	}
	if github.Plan == nil || len(github.NeedsValues) != 0 {
		t.Fatalf("github plan = %+v, needs %v", github.Plan, github.NeedsValues)
	}
	if echo := ids["echo"]; len(echo.NeedsValues) != 1 || echo.NeedsValues[0] != tokenReference {
		t.Fatalf("echo needs = %v, want the token slot", echo.NeedsValues)
	}
	if linear := ids["Linear"]; linear.Config.Headers["Authorization"] != "${secret:authorization}" || linear.Plan == nil {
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
	stores := ImportStores{File: h.file, Programs: h.programs, Keychain: h.keychain, Ledger: h.ledger}
	if err := SaveImport(ctx, stores, preview); err != nil {
		t.Fatal(err)
	}
	data, _ := h.files.ReadFile(testConfigPath)
	if strings.Contains(string(data), "_literal") || !strings.Contains(string(data), "x-top-level") || !strings.Contains(string(data), `"github-tools-2"`) {
		t.Fatalf("mcp.json = %s", data)
	}
	if value, err := h.keychain.Get(KeychainService, "github-tools/github-token"); err != nil || string(value) != "ghp_literal" {
		t.Fatalf("keychain = %q, %v", value, err)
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
	if err := SaveImport(ctx, stores, preview); !errors.Is(err, ErrImportStale) {
		t.Fatalf("second save = %v, want ErrImportStale", err)
	}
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
