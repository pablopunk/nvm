package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Sign-in endpoint refusals. Neither names the URL, which is server data.
var (
	ErrToolServerSignInClass  = errors.New("the server's sign-in service is on a network the server is not on")
	ErrToolServerSignInScheme = errors.New("the server's sign-in service does not use https")
)

// SignInPolicy is where a tool server's sign-in requests, and the sign-in page the browser opens, may go.
type SignInPolicy struct {
	// ServerClass is the address class of the tool server itself. A public server cannot point at endpoints on the
	// user's own network or computer.
	ServerClass AddressClass `json:"serverClass"`
	// PlaintextLoopback lets endpoints on this computer use http. It is a capability of tests and automation builds
	// only, never implied by the tool server being on this computer.
	PlaintextLoopback bool `json:"plaintextLoopback,omitempty"`
}

// Check refuses an endpoint the policy does not allow: one that is not https (plain http to this computer only with
// PlaintextLoopback), or one on a network the server is not on (public endpoints always pass that rule).
func (p SignInPolicy) Check(raw string) error {
	target, err := CanonicalToolServerTarget(raw)
	if err != nil {
		return ErrToolServerSignInScheme
	}
	if !strings.HasPrefix(target.URL, "https://") && !(p.PlaintextLoopback && target.Class == AddressLoopback) {
		return ErrToolServerSignInScheme
	}
	if target.Class != AddressPublic && target.Class != p.ServerClass {
		return fmt.Errorf("%w: %s address", ErrToolServerSignInClass, target.Class)
	}
	return nil
}

// ToolServerSignInClient talks to a tool server's sign-in service: metadata, registration, token and revocation
// requests. Each request must pass policy and goes through port bound to exactly its own URL, so it is direct (no
// proxy), checked at dial time, size-capped and never redirected, and it lends nothing of the server's own.
func ToolServerSignInClient(port ToolServerHTTP, policy SignInPolicy) *http.Client {
	return &http.Client{Transport: signInTransport{port: port, policy: policy}, CheckRedirect: refuseToolServerRedirect}
}

type signInTransport struct {
	port   ToolServerHTTP
	policy SignInPolicy
}

func (t signInTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.policy.Check(req.URL.String()); err != nil {
		closeRequestBody(req)
		return nil, err
	}
	target, err := CanonicalToolServerTarget(req.URL.String())
	if err != nil {
		closeRequestBody(req)
		return nil, err
	}
	return t.port.Client(ToolServerBinding{Target: target}).Transport.RoundTrip(req)
}

// FormAnswer is the status and capped body of an answer to a form post.
type FormAnswer struct {
	Status int
	Body   []byte
}

// BasicAuth is a client ID and secret sent as HTTP Basic credentials (RFC 6749 section 2.3.1).
type BasicAuth struct {
	User, Password string
}

// PostSignInForm posts an application/x-www-form-urlencoded request through client and returns the answer, its body
// capped at MaxToolServerBodyBytes. basic, when set, is sent as the Authorization header, its parts form-encoded first.
func PostSignInForm(ctx context.Context, client *http.Client, endpoint string, form url.Values, basic *BasicAuth) (FormAnswer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return FormAnswer{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if basic != nil {
		req.SetBasicAuth(url.QueryEscape(basic.User), url.QueryEscape(basic.Password))
	}
	resp, err := client.Do(req)
	if err != nil {
		return FormAnswer{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxToolServerBodyBytes))
	if err != nil {
		return FormAnswer{}, err
	}
	return FormAnswer{Status: resp.StatusCode, Body: body}, nil
}
