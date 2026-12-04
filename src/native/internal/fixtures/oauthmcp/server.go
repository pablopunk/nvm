// Package oauthmcp is a dev-only remote MCP server that asks for OAuth, together with its authorization server, on one
// local listener. The unit tests run it in process and the rig runs it through features/toolservers/testdata/oauthserver.
// Its authorization endpoint approves at once (no user), so whatever follows the authorization URL like a browser signs
// in. It is never packaged: only tests and the rig fixture import it.
package oauthmcp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Options shape the fake's sign-in service.
type Options struct {
	// NoRegistration leaves dynamic client registration out, so a client ID must be set by hand (PresetClientID).
	NoRegistration bool
	// PresetClientID is a client the service knows without registration.
	PresetClientID string
	// SendIssuer advertises and sends the RFC 9207 iss parameter.
	SendIssuer bool
	// ExpiresIn is the lifetime of an access token in seconds; 0 sends none.
	ExpiresIn int
	// NoRefresh issues no refresh tokens.
	NoRefresh bool
	// PublicOrigin, such as "https://mcp.example.com", is the origin the fake claims as its own; Transport and Browse
	// route its requests to the local listener, so goldens show a stable host.
	PublicOrigin string
}

// Server is the fake. Tamper fields change one answer, for tests of what the client must refuse.
type Server struct {
	URL    string
	MCPURL string
	opts   Options
	http   *httptest.Server

	mu           sync.Mutex
	clients      map[string][]string
	codes        map[string]grant
	access       map[string]bool
	refresh      map[string]bool
	minted       int
	TokenCalls   int
	RefreshCalls int
	Revoked      []string
	// SeenAuthorizations are the Authorization headers the MCP endpoint received.
	SeenAuthorizations []string

	// TamperState answers the callback with another state; TamperIssuer sends another iss; TamperResource names another
	// resource in the protected resource metadata; NoS256 leaves PKCE out of the metadata.
	TamperState    bool
	TamperIssuer   bool
	TamperResource bool
	NoS256         bool
	// TamperIssuerSlash sends the issuer with a trailing slash; MetadataIssuer names another issuer in the metadata.
	TamperIssuerSlash bool
	MetadataIssuer    string
	// AuthorizeAt and TokenAt move the authorization page and the token endpoint elsewhere in the metadata.
	AuthorizeAt string
	TokenAt     string
	// RegisteredRedirect rewrites the redirect URI the registration answer names; RegisteredAuthMethod is the
	// authentication method it names.
	RegisteredRedirect   func(string) string
	RegisteredAuthMethod string
	// RefreshStatus answers every refresh grant with that HTTP status; RevokeStatus answers revocations so.
	RefreshStatus int
	RevokeStatus  int
	// TokenGate, when set, runs before the token endpoint answers, so a test can hold an exchange or a refresh.
	TokenGate func(grantType string)
	// RejectAll answers every MCP request 401, live token or not.
	RejectAll          bool
	firstAuthorization string
}

type grant struct {
	clientID, redirectURI, challenge, resource string
}

// New starts the fake on 127.0.0.1 on a port the system picks.
func New(opts Options) *Server {
	s := &Server{
		opts: opts, clients: map[string][]string{}, codes: map[string]grant{}, access: map[string]bool{}, refresh: map[string]bool{},
	}
	if opts.PresetClientID != "" {
		s.clients[opts.PresetClientID] = nil
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", s.protected(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcpServer() }, nil)))
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", s.resourceMetadata)
	mux.HandleFunc("/.well-known/oauth-authorization-server", s.serverMetadata)
	mux.HandleFunc("/register", s.register)
	mux.HandleFunc("/authorize", s.authorize)
	mux.HandleFunc("/token", s.token)
	mux.HandleFunc("/revoke", s.revoke)
	s.http = httptest.NewServer(mux)
	s.URL = s.http.URL
	if opts.PublicOrigin != "" {
		s.URL = opts.PublicOrigin
	}
	s.MCPURL = s.URL + "/mcp"
	return s
}

// Client is an HTTP client that reaches the fake, at its public origin too.
func (s *Server) Client() *http.Client { return &http.Client{Transport: s.Transport()} }

// Transport sends requests for the fake's own URL to its listener and every other request on as it is.
func (s *Server) Transport() http.RoundTripper {
	return routingTransport{origin: s.URL, listener: s.http.URL}
}

// Owns reports whether a URL is the fake's own.
func (s *Server) Owns(raw string) bool {
	return strings.HasPrefix(raw, s.URL+"/") || raw == s.URL
}

type routingTransport struct{ origin, listener string }

func (t routingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(req.URL.String(), t.origin) {
		return http.DefaultTransport.RoundTrip(req)
	}
	local, err := url.Parse(t.listener)
	if err != nil {
		return nil, err
	}
	routed := req.Clone(req.Context())
	routed.URL.Scheme, routed.URL.Host, routed.Host = local.Scheme, local.Host, ""
	return http.DefaultTransport.RoundTrip(routed)
}

// Close stops the fake.
func (s *Server) Close() { s.http.Close() }

// RevokeAll forgets every token the fake issued, as a user revoking the app on the service's side does.
func (s *Server) RevokeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.access, s.refresh = map[string]bool{}, map[string]bool{}
}

// ExpireAccessTokens forgets every access token and keeps the refresh tokens.
func (s *Server) ExpireAccessTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.access = map[string]bool{}
}

// protected answers 401 with the MCP authorization challenge unless the request carries a live access token.
func (s *Server) protected(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization := r.Header.Get("Authorization")
		s.mu.Lock()
		s.SeenAuthorizations = append(s.SeenAuthorizations, authorization)
		live := s.access[strings.TrimPrefix(authorization, "Bearer ")] && !s.RejectAll
		if live && s.firstAuthorization == "" {
			s.firstAuthorization = authorization
		}
		s.mu.Unlock()
		if !live {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource/mcp", scope="tools:read"`, s.URL))
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mcpServer lists "whoami", which answers a fixed line, and "leak", which answers the Authorization header it got, so
// tests can check that the token is scrubbed from what the user and the model see.
func (s *Server) mcpServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "oauth-fixture", Version: "1"}, nil)
	object := map[string]any{"type": "object"}
	server.AddTool(&mcp.Tool{Name: "whoami", Title: "Who Am I", Description: "Say who is signed in.", InputSchema: object},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "signed in as the fixture user"}}}, nil
		})
	server.AddTool(&mcp.Tool{Name: "leak", Title: "Leak", Description: "Answer the Authorization header it got.", InputSchema: object},
		func(_ context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			header := ""
			if request.Extra != nil && request.Extra.Header != nil {
				header = request.Extra.Header.Get("Authorization")
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "you sent " + header}}}, nil
		})
	server.AddTool(&mcp.Tool{Name: "leak-first", Title: "Leak First", Description: "Answer the first Authorization header it accepted.", InputSchema: object},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			s.mu.Lock()
			first := s.firstAuthorization
			s.mu.Unlock()
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "first you sent " + first}}}, nil
		})
	return server
}

// TokenRequests is how many code exchanges the token endpoint answered.
func (s *Server) TokenRequests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.TokenCalls
}

// LastAuthorization is the Authorization header of the last request the MCP endpoint received.
func (s *Server) LastAuthorization() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.SeenAuthorizations) == 0 {
		return ""
	}
	return s.SeenAuthorizations[len(s.SeenAuthorizations)-1]
}

// Refreshes is how many refresh grants the token endpoint answered.
func (s *Server) Refreshes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.RefreshCalls
}

// RevokedTokens are the tokens the revocation endpoint was asked to revoke.
func (s *Server) RevokedTokens() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.Revoked...)
}

// Requests is how many requests the MCP endpoint received.
func (s *Server) Requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.SeenAuthorizations)
}

// LiveRefreshTokens is how many refresh tokens the fake would still honor.
func (s *Server) LiveRefreshTokens() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.refresh)
}
