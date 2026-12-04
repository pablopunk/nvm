package toolservers

import (
	"context"
	"errors"
	"fmt"
)

// Start refusals.
var (
	ErrUnknownServer  = errors.New("no such server")
	ErrServerDisabled = errors.New("the server is disabled")
)

// preparedStart is everything a start needs, computed with no side effect: the server as configured now, its plan,
// the credentials bound to that plan, both fingerprints, and the retirement epoch the preparation saw first.
type preparedStart struct {
	server      ServerConfig
	plan        LaunchPlan
	credentials map[Sink]string
	secrets     []string
	oauth       *oauthLease
	launch      string
	bindings    string
	epoch       uint64
}

// key is the generation identity: the launch fingerprint, the bindings (with their revisions) and the call timeout.
func (p preparedStart) key() string {
	return p.launch + "/" + p.bindings + "/" + p.server.Timeout.String()
}

func (h *Host) prepare(ctx context.Context, serverID string) (preparedStart, error) {
	epoch := h.currentEpoch(serverID)
	config, err := h.deps.File.Read()
	if err != nil {
		return preparedStart{}, err
	}
	server, ok := config.Server(serverID)
	if !ok {
		return preparedStart{}, fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
	}
	if server.Disabled {
		return preparedStart{}, ErrServerDisabled
	}
	plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
	if err != nil {
		return preparedStart{}, err
	}
	if err := checkLaunchApproval(h.deps.Ledger, plan); err != nil {
		return preparedStart{}, err
	}
	launch := plan.Fingerprint()
	bindings := h.deps.Ledger.CredentialBindings(serverID)
	credentials, secrets, err := resolveCredentials(bindings, h.deps.Keychain, plan)
	if err != nil {
		return preparedStart{}, err
	}
	lease, err := h.leaseOAuth(ctx, server, plan, bindings)
	if err != nil {
		return preparedStart{}, err
	}
	if lease != nil {
		secrets = append(secrets, lease.session.secrets()...)
	}
	return preparedStart{
		server: server, plan: plan, credentials: credentials, secrets: secretForms(secrets), oauth: lease, launch: launch,
		epoch: epoch, bindings: bindingsFingerprint(bindings, launch),
	}, nil
}

// currentEpoch is the server's retirement count. A start prepared under an older count installs nothing.
func (h *Host) currentEpoch(serverID string) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.epochs[serverID]
}
