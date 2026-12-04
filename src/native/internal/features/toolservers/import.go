package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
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

func (s MovedSecret) reference() Reference {
	return Reference{Kind: ReferenceSecret, Name: s.Slot}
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
	// replaces is the entry an edit the AI proposed replaces; a save refuses when the entry is no longer that one.
	replaces json.RawMessage
}

// ImportPreview is everything an import would save. Nothing activates until SaveImport. Its
// nonce ends every slot it moves a secret to and names the keychain items it stages, so two previews of the same
// source never write the same item, and a second save of one preview is told apart from another preview's entry.
type ImportPreview struct {
	Source  ImportSource
	Servers []ImportedServer
	nonce   string
}

// ReadImportSource reads an app's config file, a regular file of at most MaxConfigBytes. A missing file reports
// present false, so its import row is hidden.
func ReadImportSource(files platform.FS, path string) (data []byte, present bool, err error) {
	resolved, err := files.EvalSymlinks(path)
	if err == nil {
		data, _, err = readBoundedRegularFile(files, resolved)
	}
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
	preview := ImportPreview{Source: source, nonce: randomSuffix()[:6]}
	for _, key := range sortedKeys(entries) {
		imported, err := previewServer(ctx, programs, key, entries[key], taken, preview.nonce)
		if err != nil {
			return ImportPreview{}, err
		}
		taken[imported.ID] = true
		preview.Servers = append(preview.Servers, imported)
	}
	return preview, nil
}

func previewServer(ctx context.Context, programs platform.LocalPrograms, key string, raw json.RawMessage, taken map[string]bool, nonce string) (ImportedServer, error) {
	id := uniqueServerID(SlugServerID(key), taken)
	if err := rejectCaseVariantFields(key, raw); err != nil {
		return ImportedServer{}, err
	}
	entry, moved, err := moveLiteralSecrets(raw, nonce)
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

// secretFieldRules are the entry fields that may hold literal credentials, matched without regard to case as the
// config parser matches them, so a literal under "Env" is moved as surely as one under "env".
var secretFieldRules = []struct {
	key      string
	kind     SinkKind
	isSecret func(string) bool
}{{"env", SinkEnv, isSecretEnvName}, {"headers", SinkHeader, isSecretHeaderName}}

// moveLiteralSecrets replaces literal credentials in every case variant of env and headers by ${secret:<slot>}, each
// under a slot no other value of the server uses, and returns them.
func moveLiteralSecrets(raw json.RawMessage, nonce string) (json.RawMessage, []MovedSecret, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, nil, err
	}
	slots, err := slotsInUse(fields)
	if err != nil {
		return nil, nil, err
	}
	var moved []MovedSecret
	for _, key := range sortedKeys(fields) {
		for _, rule := range secretFieldRules {
			if !strings.EqualFold(key, rule.key) {
				continue
			}
			rewritten, found, err := moveFieldSecrets(fields[key], rule.kind, rule.isSecret, slots, nonce)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", key, err)
			}
			fields[key] = rewritten
			moved = append(moved, found...)
		}
	}
	entry, err := json.Marshal(fields)
	return entry, moved, err
}

func moveFieldSecrets(raw json.RawMessage, kind SinkKind, isSecret func(string) bool, slots map[string]bool, nonce string) (json.RawMessage, []MovedSecret, error) {
	values := map[string]string{}
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, nil, errors.New("must be an object of strings")
	}
	var moved []MovedSecret
	for _, name := range sortedKeys(values) {
		value := values[name]
		if !isSecret(name) || value == "" || referencePattern.MatchString(value) {
			continue
		}
		slot := uniqueSlot(secretSlotName(name)+"-"+nonce, slots)
		moved = append(moved, MovedSecret{Slot: slot, Sink: Sink{Kind: kind, Name: name}, value: value})
		values[name] = Reference{Kind: ReferenceSecret, Name: slot}.String()
	}
	encoded, err := json.Marshal(values)
	return encoded, moved, err
}

// slotsInUse are the secret slots the entry's values already name.
func slotsInUse(fields map[string]json.RawMessage) (map[string]bool, error) {
	slots := map[string]bool{}
	for key, raw := range fields {
		for _, rule := range secretFieldRules {
			if !strings.EqualFold(key, rule.key) {
				continue
			}
			values := map[string]string{}
			if err := json.Unmarshal(raw, &values); err != nil {
				return nil, fmt.Errorf("%s must be an object of strings", key)
			}
			for _, value := range values {
				for _, match := range referencePattern.FindAllStringSubmatch(value, -1) {
					if kind, name, ok := strings.Cut(match[1], ":"); ok && kind == string(ReferenceSecret) {
						slots[name] = true
					}
				}
			}
		}
	}
	return slots, nil
}

// uniqueSlot claims base, or base-2, base-3 and so on, whichever no value of the server uses yet.
func uniqueSlot(base string, slots map[string]bool) string {
	slot := base
	for n := 2; slots[slot]; n++ {
		slot = base + "-" + strconv.Itoa(n)
	}
	slots[slot] = true
	return slot
}

// secretSlotName is a slot name for a sink: lower-case letters, digits, dots and dashes, at most 48 long.
func secretSlotName(sinkName string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(sinkName) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	slot := b.String()
	if len(slot) > 48 {
		slot = slot[:48]
	}
	if slot == "" {
		return "secret"
	}
	return slot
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
