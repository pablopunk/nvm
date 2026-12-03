package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ImportSource is an app whose server list can be imported, or pasted JSON.
type ImportSource string

// Import sources. VS Code keeps its servers under "servers"; the others under "mcpServers".
const (
	ImportClaudeDesktop ImportSource = "claude-desktop"
	ImportCursor        ImportSource = "cursor"
	ImportVSCode        ImportSource = "vscode"
	ImportPasted        ImportSource = "pasted"
)

func (s ImportSource) serversKey() string {
	if s == ImportVSCode {
		return "servers"
	}
	return serversKey
}

// MovedSecret is a literal credential found in the source. Saving writes it to the keychain as a slot of the server
// and the config keeps only ${secret:<slot>}. Its value never enters mcp.json, logs or the AI.
type MovedSecret struct {
	Slot  string
	Sink  Sink
	value string
}

// ImportedServer is one server of an import preview: its final id, what will activate (its launch plan, or why it
// cannot), the secret slots that still need values, the literal secrets that will move to the keychain, and the
// grants its source proposed.
type ImportedServer struct {
	SourceKey      string
	ID             string
	Config         ServerConfig
	Plan           *LaunchPlan
	PlanError      string
	NeedsValues    []Reference
	MovedSecrets   []MovedSecret
	ProposedGrants []string
	entry          json.RawMessage
}

// ImportPreview is everything an import would save. Nothing activates until SaveImport.
type ImportPreview struct {
	Source  ImportSource
	Servers []ImportedServer
}

// ReadImportSource reads an app's config file. A missing file reports present false, so its import row is hidden.
func ReadImportSource(files platform.FS, path string) (data []byte, present bool, err error) {
	data, err = files.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	return data, true, nil
}

// PreviewImport parses a source and computes what saving it would do, next to the servers already configured. An
// invalid source returns its parse error and imports nothing.
func PreviewImport(ctx context.Context, programs platform.LocalPrograms, source ImportSource, data []byte, existing Config) (ImportPreview, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil || root == nil {
		return ImportPreview{}, fmt.Errorf("%w: the source is not a JSON object", ErrInvalidConfig)
	}
	entries := map[string]json.RawMessage{}
	if raw, ok := root[source.serversKey()]; ok {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return ImportPreview{}, fmt.Errorf("%w: %s must be an object of servers", ErrInvalidConfig, source.serversKey())
		}
	}
	taken := map[string]bool{}
	for _, server := range existing.Servers {
		taken[server.ID] = true
	}
	preview := ImportPreview{Source: source}
	for _, key := range sortedKeys(entries) {
		imported, err := previewServer(ctx, programs, key, entries[key], taken)
		if err != nil {
			return ImportPreview{}, err
		}
		taken[imported.ID] = true
		preview.Servers = append(preview.Servers, imported)
	}
	return preview, nil
}

func previewServer(ctx context.Context, programs platform.LocalPrograms, key string, raw json.RawMessage, taken map[string]bool) (ImportedServer, error) {
	id := uniqueServerID(SlugServerID(key), taken)
	entry, moved, err := moveLiteralSecrets(raw)
	if err != nil {
		return ImportedServer{}, fmt.Errorf("%w: server %q: %v", ErrInvalidConfig, key, err)
	}
	config, err := parseServer(id, entry)
	if err != nil {
		return ImportedServer{}, err
	}
	imported := ImportedServer{SourceKey: key, ID: id, Config: config, MovedSecrets: moved, ProposedGrants: config.ProposedGrants, entry: entry}
	plan, err := BuildLaunchPlan(ctx, programs, config)
	if err != nil {
		imported.PlanError = err.Error()
		return imported, nil
	}
	imported.Plan = &plan
	imported.NeedsValues = referencesWithoutMovedValues(plan, moved)
	return imported, nil
}

// moveLiteralSecrets replaces literal credentials in env and headers by ${secret:<slot>} and returns them.
func moveLiteralSecrets(raw json.RawMessage) (json.RawMessage, []MovedSecret, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, nil, err
	}
	var moved []MovedSecret
	for _, field := range []struct {
		key      string
		kind     SinkKind
		isSecret func(string) bool
	}{{"env", SinkEnv, isSecretEnvName}, {"headers", SinkHeader, isSecretHeaderName}} {
		values := map[string]string{}
		if rawValues, ok := fields[field.key]; ok {
			if err := json.Unmarshal(rawValues, &values); err != nil {
				return nil, nil, fmt.Errorf("%s must be an object of strings", field.key)
			}
		}
		for _, name := range sortedKeys(values) {
			value := values[name]
			if !field.isSecret(name) || value == "" || referencePattern.MatchString(value) {
				continue
			}
			slot := secretSlotName(name)
			moved = append(moved, MovedSecret{Slot: slot, Sink: Sink{Kind: field.kind, Name: name}, value: value})
			values[name] = Reference{Kind: ReferenceSecret, Name: slot}.String()
		}
		if len(values) > 0 {
			encoded, _ := json.Marshal(values)
			fields[field.key] = encoded
		}
	}
	entry, err := json.Marshal(fields)
	return entry, moved, err
}

func secretSlotName(sinkName string) string {
	return strings.ToLower(strings.ReplaceAll(sinkName, "_", "-"))
}

func referencesWithoutMovedValues(plan LaunchPlan, moved []MovedSecret) []Reference {
	movedSlots := map[string]bool{}
	for _, secret := range moved {
		movedSlots[secret.Slot] = true
	}
	var needs []Reference
	for _, slot := range plan.Credentials {
		for _, reference := range slot.References {
			if !(reference.Kind == ReferenceSecret && movedSlots[reference.Name]) {
				needs = append(needs, reference)
			}
		}
	}
	return needs
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
