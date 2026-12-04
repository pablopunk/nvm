package toolservers

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// signInChallenge is what a server's 401 said: where its protected resource metadata is and which scopes it wants.
// Both are hints; the metadata itself is checked against the server's exact target.
type signInChallenge struct {
	MetadataURL string
	Scopes      []string
}

// challengeOf reads the Bearer challenge of a 401's WWW-Authenticate headers.
func challengeOf(headers []string) signInChallenge {
	challenges, err := oauthex.ParseWWWAuthenticate(headers)
	if err != nil {
		return signInChallenge{}
	}
	var found signInChallenge
	for _, challenge := range challenges {
		if !strings.EqualFold(challenge.Scheme, "bearer") {
			continue
		}
		found.MetadataURL = challenge.Params["resource_metadata"]
		found.Scopes = strings.Fields(challenge.Params["scope"])
		return found
	}
	return found
}

// signInService is a server's sign-in service as discovery found it for one plan: the resource its tokens are bound to,
// the authorization server's checked metadata, and the scopes to ask for.
type signInService struct {
	Resource string
	Meta     *oauthex.AuthServerMeta
	Scopes   []string
	Policy   platform.SignInPolicy
}

// discoverSignIn finds the sign-in service of plan's exact target (MCP authorization, 2025-11-25): the protected
// resource metadata named by the challenge or at its well-known places, whose resource must be the target itself or its
// origin; then the authorization server metadata of its first issuer, which must offer PKCE with S256 and whose every
// endpoint, the authorization page included, must pass the plan's sign-in policy. A server without protected resource
// metadata is taken as its own authorization server (the 2025-03-26 fallback). Errors are fixed host text: metadata is
// server data and never reaches a log or the screen.
func (h *Host) discoverSignIn(ctx context.Context, plan LaunchPlan, challenge signInChallenge) (signInService, error) {
	endpoints := h.signInEndpointsFor(h.signInPolicy(plan))
	resource, issuer, scopes, err := protectedResource(ctx, endpoints, plan.Target.URL, challenge)
	if err != nil {
		return signInService{}, err
	}
	if endpoints.policy.Check(issuer) != nil {
		return signInService{}, fmt.Errorf("%w: its sign-in service is not allowed by the network policy", ErrSignInUnsupported)
	}
	meta, err := auth.GetAuthServerMetadata(ctx, issuer, platform.ToolServerSignInClient(endpoints.port, endpoints.policy))
	if err != nil || meta == nil {
		return signInService{}, fmt.Errorf("%w: its sign-in service metadata could not be read", ErrSignInUnsupported)
	}
	if meta.Issuer != issuer {
		return signInService{}, fmt.Errorf("%w: its sign-in service metadata names another issuer", ErrSignInUnsupported)
	}
	if !slices.Contains(meta.CodeChallengeMethodsSupported, "S256") {
		return signInService{}, fmt.Errorf("%w: its sign-in service does not offer PKCE with S256", ErrSignInUnsupported)
	}
	if err := checkSignInEndpoints(meta, endpoints.policy); err != nil {
		return signInService{}, err
	}
	if slices.Contains(meta.ScopesSupported, "offline_access") && !slices.Contains(scopes, "offline_access") {
		scopes = append(scopes, "offline_access")
	}
	return signInService{Resource: resource, Meta: meta, Scopes: scopes, Policy: endpoints.policy}, nil
}

// protectedResource returns the resource tokens are bound to, the issuer to sign in with and the scopes to ask for.
func protectedResource(ctx context.Context, endpoints signInEndpoints, target string, challenge signInChallenge) (string, string, []string, error) {
	for _, candidate := range metadataCandidates(target, challenge.MetadataURL) {
		client := platform.ToolServerSignInClient(endpoints.port, endpoints.policy)
		meta, err := oauthex.GetProtectedResourceMetadata(ctx, candidate.url, candidate.resource, client)
		if err != nil || meta == nil {
			continue
		}
		if len(meta.AuthorizationServers) == 0 {
			return "", "", nil, fmt.Errorf("%w: its metadata names no sign-in service", ErrSignInUnsupported)
		}
		scopes := challenge.Scopes
		if len(scopes) == 0 {
			scopes = meta.ScopesSupported
		}
		return meta.Resource, meta.AuthorizationServers[0], append([]string(nil), scopes...), nil
	}
	return target, originOf(target), append([]string(nil), challenge.Scopes...), nil
}

type metadataCandidate struct{ url, resource string }

// metadataCandidates are where protected resource metadata may be, each with the resource it must name: the challenge's
// URL and the path-inserted well-known URL for the target itself, and the root well-known URL for the target's origin.
func metadataCandidates(target, challenged string) []metadataCandidate {
	var candidates []metadataCandidate
	if challenged != "" {
		candidates = append(candidates, metadataCandidate{challenged, target})
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return candidates
	}
	withPath := *parsed
	withPath.RawQuery = ""
	withPath.Path = "/.well-known/oauth-protected-resource/" + strings.TrimLeft(parsed.Path, "/")
	root := withPath
	root.Path = "/.well-known/oauth-protected-resource"
	return append(candidates, metadataCandidate{withPath.String(), target}, metadataCandidate{root.String(), originOf(target)})
}

func originOf(target string) string {
	parsed, err := url.Parse(target)
	if err != nil {
		return target
	}
	return parsed.Scheme + "://" + parsed.Host
}

// checkSignInEndpoints refuses metadata whose authorization page or token, registration or revocation endpoint the
// policy does not allow, before the browser opens or any of them is contacted.
func checkSignInEndpoints(meta *oauthex.AuthServerMeta, policy platform.SignInPolicy) error {
	if meta.TokenEndpoint == "" || meta.AuthorizationEndpoint == "" {
		return fmt.Errorf("%w: its metadata lacks an endpoint", ErrSignInUnsupported)
	}
	for _, endpoint := range []string{meta.AuthorizationEndpoint, meta.TokenEndpoint, meta.RegistrationEndpoint, meta.RevocationEndpoint} {
		if endpoint == "" {
			continue
		}
		if err := policy.Check(endpoint); err != nil {
			return fmt.Errorf("%w: %w", ErrSignInUnsupported, err)
		}
	}
	return nil
}

// resourceServes reports whether a token bound to resource may be sent to target: the resource is the target itself or
// its origin, a trailing slash aside. The token still goes only to the exact target of the plan it was bound to.
func resourceServes(resource, target string) bool {
	return oauthex.MatchesResource([]string{resource}, target) || oauthex.MatchesResource([]string{resource}, originOf(target))
}
