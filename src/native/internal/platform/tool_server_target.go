package platform

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// AddressClass is the kind of network a tool server address belongs to. A credential approved for one class is never
// sent to an address of another, so a public name that starts resolving to a private address is refused.
type AddressClass string

// Address classes of tool server targets.
const (
	AddressPublic   AddressClass = "public"
	AddressPrivate  AddressClass = "private"
	AddressLoopback AddressClass = "loopback"
)

// AddressClassOf is the class of one resolved address. An IPv4-mapped IPv6 address is judged by its IPv4 form.
func AddressClassOf(addr netip.Addr) AddressClass {
	addr = addr.Unmap()
	switch {
	case addr.IsLoopback():
		return AddressLoopback
	case IsPublicAddress(addr):
		return AddressPublic
	}
	return AddressPrivate
}

// ToolServerTarget is the exact canonical request target of one HTTP tool server: scheme, lower-cased host, port when
// it is not the scheme's default, normalized path and any permitted query, together with the address class the user
// approved. Credentials and the session header are bound to it and to nothing else.
type ToolServerTarget struct {
	URL   string       `json:"url"`
	Class AddressClass `json:"class"`
}

// ErrToolServerURL is the error every refused tool server URL wraps.
var ErrToolServerURL = errors.New("tool server URL refused")

// credentialQueryKeys are query keys that carry a secret. A URL that holds one is refused, because a query is logged
// and shown where a header is not.
var credentialQueryKeys = map[string]bool{
	"key": true, "apikey": true, "api_key": true, "token": true, "access_token": true, "auth": true,
	"password": true, "secret": true, "client_secret": true, "sig": true, "signature": true,
}

// ambiguousPathMarks are path spellings that two servers may resolve to different resources: encoded slashes,
// backslashes and encoded dots.
var ambiguousPathMarks = []string{"%2f", "%5c", "%2e", `\`}

// CanonicalToolServerTarget checks raw against the v1 tool server URL rules and returns its canonical target. It refuses
// userinfo, fragments, ambiguous paths, credentials in the query, schemes other than https, and http to anything but a
// loopback host. A host name that is not an address literal or localhost is taken as public.
func CanonicalToolServerTarget(raw string) (ToolServerTarget, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ToolServerTarget{}, fmt.Errorf("%w: %v", ErrToolServerURL, err)
	}
	if parsed.User != nil {
		return ToolServerTarget{}, fmt.Errorf("%w: user names and passwords in the URL are not allowed", ErrToolServerURL)
	}
	if parsed.Fragment != "" || strings.Contains(raw, "#") {
		return ToolServerTarget{}, fmt.Errorf("%w: fragments are not allowed", ErrToolServerURL)
	}
	host, class, err := canonicalHost(parsed)
	if err != nil {
		return ToolServerTarget{}, err
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && !(scheme == "http" && class == AddressLoopback) {
		return ToolServerTarget{}, fmt.Errorf("%w: use https (http is allowed only to this computer)", ErrToolServerURL)
	}
	port, err := canonicalPort(parsed.Port(), scheme)
	if err != nil {
		return ToolServerTarget{}, err
	}
	path, err := canonicalPath(parsed.EscapedPath())
	if err != nil {
		return ToolServerTarget{}, err
	}
	query, err := canonicalQuery(parsed.RawQuery)
	if err != nil {
		return ToolServerTarget{}, err
	}
	canonical := scheme + "://" + joinHostPort(host, port) + path
	if query != "" {
		canonical += "?" + query
	}
	return ToolServerTarget{URL: canonical, Class: class}, nil
}

// Matches reports whether a request URL names exactly this target.
func (t ToolServerTarget) Matches(requestURL *url.URL) bool {
	if requestURL == nil {
		return false
	}
	other, err := CanonicalToolServerTarget(requestURL.String())
	return err == nil && other.URL == t.URL
}

func canonicalHost(parsed *url.URL) (string, AddressClass, error) {
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", "", fmt.Errorf("%w: the URL has no host", ErrToolServerURL)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" {
			return "", "", fmt.Errorf("%w: zoned addresses are not allowed", ErrToolServerURL)
		}
		return addr.Unmap().String(), AddressClassOf(addr), nil
	}
	if host == "localhost" {
		return host, AddressLoopback, nil
	}
	return strings.TrimSuffix(host, "."), AddressPublic, nil
}

func canonicalPort(port, scheme string) (string, error) {
	if port == "" {
		return "", nil
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", fmt.Errorf("%w: invalid port %q", ErrToolServerURL, port)
	}
	if (scheme == "https" && number == 443) || (scheme == "http" && number == 80) {
		return "", nil
	}
	return strconv.Itoa(number), nil
}

func joinHostPort(host, port string) string {
	if port == "" {
		if strings.Contains(host, ":") {
			return "[" + host + "]"
		}
		return host
	}
	return net.JoinHostPort(host, port)
}

func canonicalPath(escaped string) (string, error) {
	if escaped == "" {
		return "/", nil
	}
	lower := strings.ToLower(escaped)
	for _, mark := range ambiguousPathMarks {
		if strings.Contains(lower, mark) {
			return "", fmt.Errorf("%w: ambiguous path %q", ErrToolServerURL, escaped)
		}
	}
	if strings.Contains(escaped, "//") {
		return "", fmt.Errorf("%w: ambiguous path %q", ErrToolServerURL, escaped)
	}
	for _, segment := range strings.Split(escaped, "/") {
		if segment == "." || segment == ".." {
			return "", fmt.Errorf("%w: ambiguous path %q", ErrToolServerURL, escaped)
		}
	}
	return escaped, nil
}

func canonicalQuery(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "", fmt.Errorf("%w: invalid query: %v", ErrToolServerURL, err)
	}
	for key := range values {
		if isCredentialQueryKey(key) {
			return "", fmt.Errorf("%w: put credentials in a header, not in the query key %q", ErrToolServerURL, key)
		}
	}
	return values.Encode(), nil
}

func isCredentialQueryKey(key string) bool {
	normalized := strings.ReplaceAll(strings.ToLower(key), "-", "_")
	if credentialQueryKeys[normalized] {
		return true
	}
	return strings.HasSuffix(normalized, "_token") || strings.HasSuffix(normalized, "_key") ||
		strings.HasSuffix(normalized, "_secret")
}
