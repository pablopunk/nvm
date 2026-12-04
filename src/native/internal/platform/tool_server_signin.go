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

// ErrToolServerSignInClass refuses a sign-in endpoint on a network the tool server is not on, so a remote server cannot
// aim the host's sign-in requests at services on the user's own network or computer.
var ErrToolServerSignInClass = errors.New("the server's sign-in service is on a network the server is not on")

// SignInEndpointAllowed reports whether a sign-in endpoint of class may serve a tool server of serverClass: public
// endpoints always, private and loopback ones only for a server of the same class.
func SignInEndpointAllowed(class, serverClass AddressClass) bool {
	return class == AddressPublic || class == serverClass
}

// ToolServerSignInClient talks to a tool server's sign-in service: metadata, registration, token and revocation
// requests. Each request goes through port bound to exactly its own URL, so it is direct (no proxy), checked at dial
// time, size-capped and never redirected, and it lends nothing of the server's own: no credential, session or token.
func ToolServerSignInClient(port ToolServerHTTP, serverClass AddressClass) *http.Client {
	return &http.Client{Transport: signInTransport{port: port, serverClass: serverClass}, CheckRedirect: refuseToolServerRedirect}
}

type signInTransport struct {
	port        ToolServerHTTP
	serverClass AddressClass
}

func (t signInTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	target, err := CanonicalToolServerTarget(req.URL.String())
	if err != nil {
		closeRequestBody(req)
		return nil, err
	}
	if !SignInEndpointAllowed(target.Class, t.serverClass) {
		closeRequestBody(req)
		return nil, fmt.Errorf("%w: %s address", ErrToolServerSignInClass, target.Class)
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
