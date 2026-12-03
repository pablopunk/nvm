package toolservers

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func TestParseConfigReadsTheSupportedSubset(t *testing.T) {
	config, err := ParseConfig([]byte(`{"mcpServers": {
		"github": {"command": "npx", "args": ["-y", "pkg@1.0.0"], "env": {"A": "1"}, "cwd": "/tmp", "timeout": 120,
			"alwaysAllow": ["search"]},
		"linear": {"type": "streamable-http", "url": "https://mcp.linear.app/mcp", "headers": {"X": "y"}},
		"legacy": {"type": "sse", "url": "https://example.com/sse"},
		"weird": {"type": "websocket", "url": "wss://example.com"},
		"slow": {"command": "x", "timeout": 100000, "disabled": true}
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, server := range config.Servers {
		ids = append(ids, server.ID)
	}
	if strings.Join(ids, ",") != "github,legacy,linear,slow,weird" {
		t.Fatalf("ids = %v, want sorted", ids)
	}
	github, _ := config.Server("github")
	if github.Transport != TransportStdio || github.Timeout != 2*time.Minute || github.ProposedGrants[0] != "search" || github.Cwd != "/tmp" {
		t.Fatalf("github = %+v", github)
	}
	linear, _ := config.Server("linear")
	if linear.Transport != TransportHTTP || linear.Unavailable != "" {
		t.Fatalf("linear = %+v", linear)
	}
	for _, id := range []string{"legacy", "weird"} {
		if server, _ := config.Server(id); server.Unavailable == "" {
			t.Errorf("%s loaded as available", id)
		}
	}
	if slow, _ := config.Server("slow"); slow.Timeout != MaxCallTimeout || !slow.Disabled {
		t.Fatalf("slow = %+v", slow)
	}
}

func TestParseConfigRejectsInvalidDocumentsAndPlaceholders(t *testing.T) {
	for _, data := range []string{`[]`, `null`, `{"mcpServers": []}`, `{"mcpServers": {"a": 1}}`, `{`} {
		if _, err := ParseConfig([]byte(data)); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("ParseConfig(%s) = %v, want ErrInvalidConfig", data, err)
		}
	}
	if config, err := ParseConfig(nil); err != nil || len(config.Servers) != 0 {
		t.Fatalf("empty file = %+v, %v", config, err)
	}
	for _, value := range []string{"${input:token}", "${secret:}", "${env:A B}", "${secret}"} {
		if _, err := parseReferences(value); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("parseReferences(%q) = %v", value, err)
		}
	}
	references, err := parseReferences("Bearer ${secret:api-key} ${env:TEAM}")
	if err != nil || len(references) != 2 || references[1] != (Reference{Kind: ReferenceEnv, Name: "TEAM"}) {
		t.Fatalf("references = %+v, %v", references, err)
	}
}

func TestConfigFileKeepsUnknownKeysAndWritesMode0600(t *testing.T) {
	files := fake.NewFS()
	files.Seed(testConfigPath, []byte(echoConfig))
	file := OpenConfigFile(files, testConfigPath)
	err := file.Update(func(editor *ConfigEditor) error {
		return editor.SetField("echo", "disabled", true)
	})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := files.ReadFile(testConfigPath)
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	server := root["mcpServers"].(map[string]any)["echo"].(map[string]any)
	if root["x-top-level"] == nil || server["x-editor"] == nil || server["disabled"] != true || server["command"] != "echo-mcp" {
		t.Fatalf("written = %s", data)
	}
	info, _ := files.Stat(testConfigPath)
	if info.Mode().Perm() != configFileMode {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestConfigFileNeverWritesOverAnInvalidFile(t *testing.T) {
	files := fake.NewFS()
	files.Seed(testConfigPath, []byte(`{"mcpServers": `))
	file := OpenConfigFile(files, testConfigPath)
	if err := file.Update(func(editor *ConfigEditor) error { editor.RemoveServer("x"); return nil }); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("Update over an invalid file = %v", err)
	}
	if data, _ := files.ReadFile(testConfigPath); string(data) != `{"mcpServers": ` {
		t.Fatalf("invalid file was rewritten: %s", data)
	}
}

// TestConfigWriteConflictsWhenTheFileChangesDuringStaging: an edit, or a symbolic link retargeted to another file
// with the same content, between staging and the final check produces a conflict, not a write.
func TestConfigWriteConflictsWhenTheFileChangesDuringStaging(t *testing.T) {
	cases := map[string]func(files *fake.FS){
		"edit in place": func(files *fake.FS) {
			_ = files.WriteFile("/dotfiles/mcp.json", []byte(echoConfig+" "), 0o600)
		},
		"replaced file": func(files *fake.FS) {
			files.Seed("/dotfiles/mcp.json", []byte(echoConfig))
		},
		"link retarget": func(files *fake.FS) {
			files.Seed("/other/mcp.json", []byte(echoConfig))
			files.SeedSymlink(testConfigPath, "/other/mcp.json")
		},
	}
	for name, change := range cases {
		files := fake.NewFS()
		files.Seed("/dotfiles/mcp.json", []byte(echoConfig))
		files.SeedSymlink(testConfigPath, "/dotfiles/mcp.json")
		file := OpenConfigFile(files, testConfigPath)
		file.beforeCommit = func() { change(files) }
		err := file.Update(func(editor *ConfigEditor) error { return editor.SetField("echo", "disabled", true) })
		if !errors.Is(err, ErrConfigConflict) {
			t.Fatalf("%s: Update = %v, want ErrConfigConflict", name, err)
		}
		for _, path := range []string{"/dotfiles/mcp.json", "/other/mcp.json"} {
			if data, err := files.ReadFile(path); err == nil && strings.Contains(string(data), `"disabled"`) {
				t.Fatalf("%s: %s was written despite the conflict", name, path)
			}
		}
		for _, path := range files.Paths() {
			if strings.HasSuffix(path, ".tmp") {
				t.Fatalf("%s: staged file %s was left behind", name, path)
			}
		}
	}
}

func TestConfigWriteFollowsTheLinkWhenNothingChanged(t *testing.T) {
	files := fake.NewFS()
	files.Seed("/dotfiles/mcp.json", []byte(echoConfig))
	files.SeedSymlink(testConfigPath, "/dotfiles/mcp.json")
	file := OpenConfigFile(files, testConfigPath)
	if err := file.Update(func(editor *ConfigEditor) error { return editor.DeleteField("echo", "args") }); err != nil {
		t.Fatal(err)
	}
	info, err := files.Lstat(testConfigPath)
	if err != nil || info.Mode().Type() != fs.ModeSymlink {
		t.Fatalf("the link was replaced: %v", err)
	}
	if data, _ := files.ReadFile("/dotfiles/mcp.json"); strings.Contains(string(data), "--stdio") {
		t.Fatalf("target not updated: %s", data)
	}
}
