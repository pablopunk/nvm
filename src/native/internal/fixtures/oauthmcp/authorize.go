package oauthmcp

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (s *Server) resourceMetadata(w http.ResponseWriter, _ *http.Request) {
	resource := s.MCPURL
	if s.TamperResource {
		resource = s.URL + "/elsewhere"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"resource": resource, "authorization_servers": []string{s.URL}, "scopes_supported": []string{"tools:read"},
	})
}

func (s *Server) serverMetadata(w http.ResponseWriter, _ *http.Request) {
	meta := map[string]any{
		"issuer": s.URL, "authorization_endpoint": s.URL + "/authorize", "token_endpoint": s.URL + "/token",
		"revocation_endpoint": s.URL + "/revoke", "response_types_supported": []string{"code"},
		"scopes_supported": []string{"tools:read", "offline_access"}, "code_challenge_methods_supported": []string{"S256"},
		"authorization_response_iss_parameter_supported": s.opts.SendIssuer,
	}
	if !s.opts.NoRegistration {
		meta["registration_endpoint"] = s.URL + "/register"
	}
	if s.NoS256 {
		meta["code_challenge_methods_supported"] = []string{"plain"}
	}
	if s.MetadataIssuer != "" {
		meta["issuer"] = s.MetadataIssuer
	}
	if s.AuthorizeAt != "" {
		meta["authorization_endpoint"] = s.AuthorizeAt
	}
	if s.TokenAt != "" {
		meta["token_endpoint"] = s.TokenAt
	}
	writeJSON(w, http.StatusOK, meta)
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var request struct {
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.RedirectURIs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_redirect_uri"})
		return
	}
	s.mu.Lock()
	s.minted++
	clientID := fmt.Sprintf("client-%d", s.minted)
	s.clients[clientID] = request.RedirectURIs
	s.mu.Unlock()
	answered := request.RedirectURIs
	if s.RegisteredRedirect != nil {
		answered = []string{s.RegisteredRedirect(request.RedirectURIs[0])}
	}
	method := "none"
	if s.RegisteredAuthMethod != "" {
		method = s.RegisteredAuthMethod
	}
	writeJSON(w, http.StatusCreated, map[string]any{"client_id": clientID, "redirect_uris": answered, "token_endpoint_auth_method": method})
}

// authorize approves at once and sends the browser back to the redirect URI, which must be exactly one the client
// registered (any loopback port for a preset client, as RFC 8252 allows).
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	redirectURI := query.Get("redirect_uri")
	s.mu.Lock()
	registered, known := s.clients[query.Get("client_id")]
	s.mu.Unlock()
	switch {
	case !known:
		http.Error(w, "unknown client", http.StatusBadRequest)
		return
	case registered != nil && !slices.Contains(registered, redirectURI), registered == nil && !strings.HasPrefix(redirectURI, "http://127.0.0.1:"):
		http.Error(w, "redirect_uri does not match", http.StatusBadRequest)
		return
	case query.Get("response_type") != "code" || query.Get("code_challenge_method") != "S256" || query.Get("resource") != s.MCPURL:
		http.Error(w, "bad authorization request", http.StatusBadRequest)
		return
	}
	code := s.mint("code")
	s.mu.Lock()
	s.codes[code] = grant{clientID: query.Get("client_id"), redirectURI: redirectURI, challenge: query.Get("code_challenge"), resource: query.Get("resource")}
	s.mu.Unlock()
	back, _ := url.Parse(redirectURI)
	answer := back.Query()
	answer.Set("code", code)
	answer.Set("state", query.Get("state"))
	if s.TamperState {
		answer.Set("state", "forged")
	}
	if s.opts.SendIssuer || s.TamperIssuer || s.TamperIssuerSlash {
		answer.Set("iss", s.URL)
		if s.TamperIssuer {
			answer.Set("iss", "https://evil.example")
		}
		if s.TamperIssuerSlash {
			answer.Set("iss", s.URL+"/")
		}
	}
	back.RawQuery = answer.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	if r.PostForm.Get("resource") != s.MCPURL {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_target"})
		return
	}
	if s.TokenGate != nil {
		s.TokenGate(r.PostForm.Get("grant_type"))
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.exchange(w, r.PostForm)
	case "refresh_token":
		s.refreshGrant(w, r.PostForm)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
	}
}

func (s *Server) exchange(w http.ResponseWriter, form url.Values) {
	s.mu.Lock()
	s.TokenCalls++
	issued, ok := s.codes[form.Get("code")]
	delete(s.codes, form.Get("code"))
	s.mu.Unlock()
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	if !ok || issued.clientID != form.Get("client_id") || issued.redirectURI != form.Get("redirect_uri") ||
		base64.RawURLEncoding.EncodeToString(sum[:]) != issued.challenge {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	s.issueTokens(w)
}

func (s *Server) refreshGrant(w http.ResponseWriter, form url.Values) {
	s.mu.Lock()
	s.RefreshCalls++
	if s.RefreshStatus != 0 {
		s.mu.Unlock()
		writeJSON(w, s.RefreshStatus, map[string]string{"error": "temporarily_unavailable"})
		return
	}
	live := s.refresh[form.Get("refresh_token")]
	delete(s.refresh, form.Get("refresh_token"))
	s.mu.Unlock()
	if !live {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "the refresh token is gone"})
		return
	}
	s.issueTokens(w)
}

func (s *Server) issueTokens(w http.ResponseWriter) {
	answer := map[string]any{"access_token": s.mint("access"), "token_type": "Bearer"}
	if s.opts.ExpiresIn > 0 {
		answer["expires_in"] = s.opts.ExpiresIn
	}
	s.mu.Lock()
	s.access[answer["access_token"].(string)] = true
	s.mu.Unlock()
	if !s.opts.NoRefresh {
		refresh := s.mint("refresh")
		s.mu.Lock()
		s.refresh[refresh] = true
		s.mu.Unlock()
		answer["refresh_token"] = refresh
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	token := r.PostForm.Get("token")
	s.mu.Lock()
	s.Revoked = append(s.Revoked, token)
	status := http.StatusOK
	if s.RevokeStatus != 0 {
		status = s.RevokeStatus
	} else {
		delete(s.access, token)
		delete(s.refresh, token)
	}
	s.mu.Unlock()
	w.WriteHeader(status)
}

func (s *Server) mint(kind string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.minted++
	return fmt.Sprintf("%s-%d-secret", kind, s.minted)
}

// Browse does what a browser does with an authorization URL: it opens it and follows the redirect back to the loopback
// receiver. It is the URL opener of tests and of the rig, which cannot drive a real browser.
func Browse(rawURL string) error {
	return browseWith(http.DefaultClient, rawURL)
}

// Browse follows an authorization URL of this fake, at its public origin too, back to the loopback receiver.
func (s *Server) Browse(rawURL string) error {
	return browseWith(s.Client(), rawURL)
}

func browseWith(client *http.Client, rawURL string) error {
	resp, err := client.Get(rawURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.Request.URL.Path != CallbackPath {
		return fmt.Errorf("the sign-in page answered HTTP %d instead of sending the browser back", resp.StatusCode)
	}
	return nil
}

// CallbackPath is the path of the host's loopback receiver, where a finished sign-in sends the browser.
const CallbackPath = "/oauth/callback"
