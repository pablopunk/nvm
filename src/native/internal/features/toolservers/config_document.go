package toolservers

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// serversKey is the object of mcp.json that holds the servers.
const serversKey = "mcpServers"

// configDocument is mcp.json as raw JSON: every key the app does not use, at the top level and inside each server, is
// kept byte for byte when the document is written back.
type configDocument struct {
	root    map[string]json.RawMessage
	entries map[string]json.RawMessage
}

func decodeConfigDocument(data []byte) (*configDocument, error) {
	doc := &configDocument{root: map[string]json.RawMessage{}, entries: map[string]json.RawMessage{}}
	if len(bytes.TrimSpace(data)) == 0 {
		return doc, nil
	}
	if err := json.Unmarshal(data, &doc.root); err != nil || doc.root == nil {
		return nil, fmt.Errorf("%w: the file is not a JSON object", ErrInvalidConfig)
	}
	raw, ok := doc.root[serversKey]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return doc, nil
	}
	if err := json.Unmarshal(raw, &doc.entries); err != nil {
		return nil, fmt.Errorf("%w: %s must be an object of servers", ErrInvalidConfig, serversKey)
	}
	for id, entry := range doc.entries {
		if !isJSONObject(entry) {
			return nil, fmt.Errorf("%w: server %q must be an object", ErrInvalidConfig, id)
		}
	}
	return doc, nil
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

func (d *configDocument) servers() map[string]json.RawMessage {
	return d.entries
}

func (d *configDocument) encode() ([]byte, error) {
	servers, err := json.Marshal(d.entries)
	if err != nil {
		return nil, err
	}
	d.root[serversKey] = servers
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(d.root); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ConfigEditor changes servers of mcp.json and keeps every key it does not touch.
type ConfigEditor struct {
	doc *configDocument
}

// SetField sets one key of a server entry, creating the server when it is new.
func (e *ConfigEditor) SetField(serverID, key string, value any) error {
	fields, err := e.fields(serverID)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	fields[key] = encoded
	return e.store(serverID, fields)
}

// DeleteField removes one key of a server entry.
func (e *ConfigEditor) DeleteField(serverID, key string) error {
	fields, err := e.fields(serverID)
	if err != nil {
		return err
	}
	delete(fields, key)
	return e.store(serverID, fields)
}

// RemoveServer deletes a server entry.
func (e *ConfigEditor) RemoveServer(serverID string) {
	delete(e.doc.entries, serverID)
}

// HasServer reports whether a server entry exists.
func (e *ConfigEditor) HasServer(serverID string) bool {
	_, ok := e.doc.entries[serverID]
	return ok
}

func (e *ConfigEditor) fields(serverID string) (map[string]json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	raw, ok := e.doc.entries[serverID]
	if !ok {
		return fields, nil
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, fmt.Errorf("%w: server %q: %v", ErrInvalidConfig, serverID, err)
	}
	return fields, nil
}

func (e *ConfigEditor) store(serverID string, fields map[string]json.RawMessage) error {
	encoded, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	e.doc.entries[serverID] = encoded
	return nil
}

// requireEntry refuses when the server's entry is gone or is no longer expected, the entry a question showed.
func (e *ConfigEditor) requireEntry(serverID string, expected json.RawMessage) error {
	current, ok := e.doc.entries[serverID]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
	}
	if !sameEntry(current, expected) {
		return ErrPlanChanged
	}
	return nil
}

// putServer stores a whole server entry, as an import does.
func (e *ConfigEditor) putServer(serverID string, entry json.RawMessage) {
	e.doc.entries[serverID] = entry
}
