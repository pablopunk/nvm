package toolservers

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Transport is how Nevermind talks to a server.
type Transport string

// Supported transports. Any other transport loads as unavailable.
const (
	TransportStdio Transport = "stdio"
	TransportHTTP  Transport = "http"
)

// DefaultCallTimeout and MaxCallTimeout bound one tool call. A server's timeout setting is in seconds.
const (
	DefaultCallTimeout = 60 * time.Second
	MaxCallTimeout     = 10 * time.Minute
)

// ServerConfig is one server of mcp.json, in the supported subset of the common mcpServers shape. Unavailable holds
// the reason a server cannot run, such as an unsupported transport; it is still listed.
type ServerConfig struct {
	ID             string
	Transport      Transport
	Command        string
	Args           []string
	Env            map[string]string
	Cwd            string
	URL            string
	Headers        map[string]string
	Disabled       bool
	Timeout        time.Duration
	ProposedGrants []string
	Unavailable    string
}

// Config is every server of mcp.json, sorted by id.
type Config struct {
	Servers []ServerConfig
}

// Server returns the server with id.
func (c Config) Server(id string) (ServerConfig, bool) {
	for _, server := range c.Servers {
		if server.ID == id {
			return server, true
		}
	}
	return ServerConfig{}, false
}

// ErrInvalidConfig is wrapped by every mcp.json parse error.
var ErrInvalidConfig = errors.New("mcp.json is not valid")

// rawServer is the JSON shape of one server entry.
type rawServer struct {
	Type        string            `json:"type"`
	Transport   string            `json:"transport"`
	Command     string            `json:"command"`
	Args        []string          `json:"args"`
	Env         map[string]string `json:"env"`
	Cwd         string            `json:"cwd"`
	URL         string            `json:"url"`
	Headers     map[string]string `json:"headers"`
	Disabled    bool              `json:"disabled"`
	Timeout     *float64          `json:"timeout"`
	AlwaysAllow []string          `json:"alwaysAllow"`
}

// ParseConfig reads the servers of an mcp.json document. An empty document has no servers.
func ParseConfig(data []byte) (Config, error) {
	doc, err := decodeConfigDocument(data)
	if err != nil {
		return Config{}, err
	}
	return configFromServers(doc.servers())
}

func configFromServers(entries map[string]json.RawMessage) (Config, error) {
	config := Config{}
	for id, raw := range entries {
		server, err := parseServer(id, raw)
		if err != nil {
			return Config{}, err
		}
		config.Servers = append(config.Servers, server)
	}
	sort.Slice(config.Servers, func(i, j int) bool { return config.Servers[i].ID < config.Servers[j].ID })
	return config, nil
}

// serverFieldNames are the entry keys the parser reads. JSON decoding matches them without regard to case, so an entry
// with two spellings of one (such as "Headers" and "headers") is refused: which one counts would differ between the
// parser, the import's checks and the entry that is written.
var serverFieldNames = []string{"type", "transport", "command", "args", "env", "cwd", "url", "headers", "disabled", "timeout", "alwaysallow"}

func rejectCaseVariantFields(id string, raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("%w: server %q: %v", ErrInvalidConfig, id, err)
	}
	for _, name := range serverFieldNames {
		spellings := 0
		for key := range fields {
			if strings.EqualFold(key, name) {
				spellings++
			}
		}
		if spellings > 1 {
			return fmt.Errorf("%w: server %q spells %q more than one way", ErrInvalidConfig, id, name)
		}
	}
	return nil
}

func parseServer(id string, raw json.RawMessage) (ServerConfig, error) {
	if err := rejectCaseVariantFields(id, raw); err != nil {
		return ServerConfig{}, err
	}
	var entry rawServer
	if err := json.Unmarshal(raw, &entry); err != nil {
		return ServerConfig{}, fmt.Errorf("%w: server %q: %v", ErrInvalidConfig, id, err)
	}
	server := ServerConfig{
		ID: id, Command: entry.Command, Args: entry.Args, Env: entry.Env, Cwd: entry.Cwd, URL: entry.URL,
		Headers: entry.Headers, Disabled: entry.Disabled, Timeout: callTimeout(entry.Timeout),
		ProposedGrants: entry.AlwaysAllow,
	}
	server.Transport, server.Unavailable = resolveTransport(entry)
	return server, nil
}

// resolveTransport reads type (or transport), inferring stdio from a command and http from a URL when neither is set.
func resolveTransport(entry rawServer) (Transport, string) {
	kind := strings.ToLower(strings.TrimSpace(entry.Type))
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(entry.Transport))
	}
	switch {
	case kind == "" && entry.Command != "":
		return TransportStdio, ""
	case kind == "" && entry.URL != "":
		return TransportHTTP, ""
	case kind == "stdio":
		return TransportStdio, missingField(entry.Command == "", "command")
	case kind == "http" || kind == "streamable-http" || kind == "streamablehttp":
		return TransportHTTP, missingField(entry.URL == "", "url")
	case kind == "sse":
		return Transport(kind), "the SSE transport is not supported; use Streamable HTTP"
	case kind == "":
		return "", "the server has neither a command nor a url"
	}
	return Transport(kind), fmt.Sprintf("the %q transport is not supported", kind)
}

func missingField(missing bool, name string) string {
	if missing {
		return "the server has no " + name
	}
	return ""
}

// callTimeout reads a timeout in seconds, clamping it to MaxCallTimeout before converting, so a huge value cannot
// overflow into a negative or tiny duration.
func callTimeout(seconds *float64) time.Duration {
	if seconds == nil || !(*seconds > 0) {
		return DefaultCallTimeout
	}
	if *seconds >= MaxCallTimeout.Seconds() {
		return MaxCallTimeout
	}
	return time.Duration(*seconds * float64(time.Second))
}
