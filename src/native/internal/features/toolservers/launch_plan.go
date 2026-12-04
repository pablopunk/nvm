package toolservers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// SinkKind is where a credential is delivered.
type SinkKind string

// Credential sinks: an environment variable of a stdio server, or a header of an HTTP server.
const (
	SinkEnv    SinkKind = "env"
	SinkHeader SinkKind = "header"
)

// Sink is the exact place one credential goes.
type Sink struct {
	Kind SinkKind `json:"kind"`
	Name string   `json:"name"`
}

// CredentialSlot is one env variable or header whose value holds references. Template is the configured value with
// its placeholders; the resolved value exists only at start.
type CredentialSlot struct {
	Sink       Sink        `json:"sink"`
	Template   string      `json:"template"`
	References []Reference `json:"references"`
}

// LaunchPlan is the canonical, host-computed form of one server config: what exactly starts or is contacted, and
// where each credential goes. Its fingerprint is what a launch approval binds.
type LaunchPlan struct {
	ServerID      string                     `json:"serverId"`
	Transport     Transport                  `json:"transport"`
	Program       *platform.ProgramIdentity  `json:"program,omitempty"`
	Args          []string                   `json:"args,omitempty"`
	Dir           string                     `json:"dir,omitempty"`
	Env           map[string]string          `json:"env,omitempty"`
	Target        *platform.ToolServerTarget `json:"target,omitempty"`
	Headers       map[string]string          `json:"headers,omitempty"`
	Credentials   []CredentialSlot           `json:"credentials,omitempty"`
	StandingGrant bool                       `json:"standingGrant,omitempty"`
	// Timeout is the call timeout, so the plan an import preview showed names it too.
	Timeout time.Duration `json:"timeout,omitempty"`
}

// Fingerprint is a hash of the whole plan. Any change of program identity, argv, folder, literal env, target, header
// or credential sink changes it.
func (p LaunchPlan) Fingerprint() string {
	encoded, _ := json.Marshal(p)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// ErrServerUnavailable means a server's config cannot run at all, such as an unsupported transport.
var ErrServerUnavailable = errors.New("server is unavailable")

// reservedHeaderNames are headers the transport owns. A config may not set them.
var reservedHeaderNames = map[string]bool{
	"host": true, "content-length": true, "content-type": true, "accept": true, "connection": true,
	"transfer-encoding": true, "mcp-session-id": true, "mcp-protocol-version": true, "last-event-id": true,
}

// BuildLaunchPlan computes the plan of server. A stdio command is resolved and identified through programs.
func BuildLaunchPlan(ctx context.Context, programs platform.LocalPrograms, server ServerConfig) (LaunchPlan, error) {
	if server.Unavailable != "" {
		return LaunchPlan{}, fmt.Errorf("%w: %s", ErrServerUnavailable, server.Unavailable)
	}
	plan := LaunchPlan{ServerID: server.ID, Transport: server.Transport, Timeout: server.Timeout}
	var err error
	switch server.Transport {
	case TransportStdio:
		err = fillStdioPlan(ctx, programs, server, &plan)
	case TransportHTTP:
		err = fillHTTPPlan(server, &plan)
	default:
		err = fmt.Errorf("%w: transport %q", ErrServerUnavailable, server.Transport)
	}
	if err != nil {
		return LaunchPlan{}, err
	}
	return plan, nil
}

func fillStdioPlan(ctx context.Context, programs platform.LocalPrograms, server ServerConfig, plan *LaunchPlan) error {
	if server.Cwd != "" && !filepath.IsAbs(server.Cwd) {
		return fmt.Errorf("%w: cwd %q is not absolute", ErrInvalidConfig, server.Cwd)
	}
	literals, credentials, err := splitCredentials(SinkEnv, server.Env)
	if err != nil {
		return err
	}
	if err := refuseCredentialsInLookupVariables(credentials); err != nil {
		return err
	}
	identity, err := programs.Identify(ctx, server.Command, literals)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrServerUnavailable, err)
	}
	plan.Program = &identity
	plan.Args = append([]string(nil), server.Args...)
	plan.Dir = server.Cwd
	plan.StandingGrant = runsUnpinnedPackage(server.Command, server.Args)
	plan.Env, plan.Credentials = literals, credentials
	return nil
}

// refuseCredentialsInLookupVariables keeps PATH literal: the program and its interpreter are identified with the
// plan's literal PATH, so a PATH that only exists at launch could run something else.
func refuseCredentialsInLookupVariables(credentials []CredentialSlot) error {
	for _, slot := range credentials {
		if strings.EqualFold(slot.Sink.Name, "PATH") {
			return fmt.Errorf("%w: PATH cannot hold a placeholder", ErrInvalidConfig)
		}
	}
	return nil
}

func fillHTTPPlan(server ServerConfig, plan *LaunchPlan) error {
	target, err := platform.CanonicalToolServerTarget(server.URL)
	if err != nil {
		return err
	}
	for name := range server.Headers {
		if reservedHeaderNames[strings.ToLower(name)] {
			return fmt.Errorf("%w: header %q is set by the transport", ErrInvalidConfig, name)
		}
	}
	plan.Target = &target
	literals, credentials, err := splitCredentials(SinkHeader, server.Headers)
	plan.Headers, plan.Credentials = literals, credentials
	return err
}

// splitCredentials separates literal values from values with references, which become credential slots.
func splitCredentials(kind SinkKind, values map[string]string) (map[string]string, []CredentialSlot, error) {
	literals := map[string]string{}
	var credentials []CredentialSlot
	for name, value := range values {
		if err := validSinkName(Sink{Kind: kind, Name: name}); err != nil {
			return nil, nil, err
		}
		references, err := parseReferences(value)
		if err != nil {
			return nil, nil, err
		}
		if len(references) == 0 {
			literals[name] = value
			continue
		}
		credentials = append(credentials, CredentialSlot{Sink: Sink{Kind: kind, Name: name}, Template: value, References: references})
	}
	sort.Slice(credentials, func(i, j int) bool { return credentials[i].Sink.Name < credentials[j].Sink.Name })
	if len(literals) == 0 {
		literals = nil
	}
	return literals, credentials, nil
}

// packageRunners run a registry package by name. The registry decides what runs unless the package is pinned.
var packageRunners = map[string]bool{"npx": true, "pnpx": true, "bunx": true, "uvx": true}

// runsUnpinnedPackage reports whether command runs a registry package without an exact version, so the approval binds
// the package manager but not what it downloads later: a standing grant.
func runsUnpinnedPackage(command string, args []string) bool {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(filepath.Base(command), ".cmd"), ".exe"))
	switch {
	case packageRunners[name]:
	case name == "pipx" && len(args) > 0 && args[0] == "run":
		args = args[1:]
	case (name == "npm" || name == "pnpm") && len(args) > 0 && (args[0] == "exec" || args[0] == "dlx"):
		args = args[1:]
	default:
		return false
	}
	pkg := firstPositional(args)
	return pkg == "" || !isPinnedPackage(pkg)
}

func firstPositional(args []string) string {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return arg
		}
	}
	return ""
}

// isPinnedPackage reports whether a package spec names an exact version: name@1.2.3, @scope/name@1.2.3 or name==1.2.3.
func isPinnedPackage(spec string) bool {
	if _, version, ok := strings.Cut(spec, "=="); ok {
		return isExactVersion(version)
	}
	at := strings.LastIndex(spec, "@")
	if at <= 0 {
		return false
	}
	return isExactVersion(spec[at+1:])
}

func isExactVersion(version string) bool {
	if version == "" || strings.ContainsAny(version, "^~*xX<> |") || version == "latest" {
		return false
	}
	return version[0] >= '0' && version[0] <= '9'
}
