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
}

// discoverSignIn finds the sign-in service of plan's exact target (MCP authorization, 2025-11-25): the protected
// resource metadata named by the challenge or at its well-known places, whose resource must be the target itself or its
// origin; then the authorization server metadata of its first issuer, which must offer PKCE with S256. A server
// without protected resource metadata is taken as its own authorization server (the 2025-03-26 fallback).
func (h *Host) discoverSignIn(ctx context.Context, plan LaunchPlan, challenge signInChallenge) (signInService, error) {
	resource, issuer, scopes, err := protectedResource(ctx, h.signInEndpoints(plan.Target.Class), plan.Target.URL, challenge)
	if err != nil {
		return signInService{}, err
	}
	meta, err := auth.GetAuthServerMetadata(ctx, issuer, platform.ToolServerSignInClient(h.deps.HTTP, plan.Target.Class))
	if err != nil {
		return signInService{}, fmt.Errorf("%w: %v", ErrSignInUnsupported, err)
	}
	if meta == nil {
		return signInService{}, fmt.Errorf("%w: its sign-in service publishes no metadata", ErrSignInUnsupported)
	}
	if !slices.Contains(meta.CodeChallengeMethodsSupported, "S256") {
		return signInService{}, fmt.Errorf("%w: its sign-in service does not offer PKCE with S256", ErrSignInUnsupported)
	}
	if err := checkSignInEndpoints(meta, plan.Target.Class); err != nil {
		return signInService{}, err
	}
	if slices.Contains(meta.ScopesSupported, "offline_access") && !slices.Contains(scopes, "offline_access") {
		scopes = append(scopes, "offline_access")
	}
	return signInService{Resource: resource, Meta: meta, Scopes: scopes}, nil
}

// protectedResource returns the resource tokens are bound to, the issuer to sign in with and the scopes to ask for.
func protectedResource(ctx context.Context, endpoints signInEndpoints, target string, challenge signInChallenge) (string, string, []string, error) {
	for _, candidate := range metadataCandidates(target, challenge.MetadataURL) {
		client := platform.ToolServerSignInClient(endpoints.port, endpoints.class)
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

// checkSignInEndpoints refuses a token, registration or revocation endpoint on a network the server is not on.
func checkSignInEndpoints(meta *oauthex.AuthServerMeta, targetClass platform.AddressClass) error {
	for _, endpoint := range []string{meta.TokenEndpoint, meta.RegistrationEndpoint, meta.RevocationEndpoint} {
		if endpoint == "" {
			continue
		}
		target, err := platform.CanonicalToolServerTarget(endpoint)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrSignInUnsupported, err)
		}
		if !platform.SignInEndpointAllowed(target.Class, targetClass) {
			return platform.ErrToolServerSignInClass
		}
	}
	if meta.TokenEndpoint == "" || meta.AuthorizationEndpoint == "" {
		return fmt.Errorf("%w: its metadata lacks an endpoint", ErrSignInUnsupported)
	}
	return nil
}

// resourceServes reports whether a token bound to resource may be sent to target: the resource is the target itself or
// its origin, a trailing slash aside. The token still goes only to the exact target of the plan it was bound to.
func resourceServes(resource, target string) bool {
	return oauthex.MatchesResource([]string{resource}, target) || oauthex.MatchesResource([]string{resource}, originOf(target))
}
