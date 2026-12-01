package tools

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode"
)

// webAddress is the form two web addresses with a plain ASCII host are compared in, one field per component, so no
// component can spill into another: an IPv6 host such as [::1:8080] never reads as the host ::1 on port 8080. Scheme and
// host are in lower case, the default port is dropped and an empty path is "/". The query and fragment are kept as
// written, and an empty query or fragment ("?" or "#" with nothing after it) is kept apart from none.
type webAddress struct {
	Scheme      string `json:"scheme"`
	Hostname    string `json:"hostname"`
	Port        string `json:"port"`
	Path        string `json:"path"`
	HasQuery    bool   `json:"hasQuery"`
	Query       string `json:"query"`
	HasFragment bool   `json:"hasFragment"`
	Fragment    string `json:"fragment"`
}

var (
	errWebAddressSpaces = errors.New("a web address cannot contain spaces or line breaks")
	errNotAWebAddress   = errors.New("only web addresses that start with http:// or https:// can be opened")
)

// openableWebAddress parses raw as an address open_url may open: http or https, with a host, without a user name and
// without any whitespace, which a browser would strip or encode into another address than the one the user read.
func openableWebAddress(raw string) (*url.URL, error) {
	if strings.ContainsFunc(raw, unicode.IsSpace) {
		return nil, errWebAddressSpaces
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || parsed.Hostname() == "" {
		return nil, errNotAWebAddress
	}
	if scheme := strings.ToLower(parsed.Scheme); scheme != "http" && scheme != "https" {
		return nil, errNotAWebAddress
	}
	return parsed, nil
}

// webAddressTarget names the address raw opens, for keying the user's refusal. Only an address whose host is plain
// ASCII is folded to its compared form; any other host is named by the exact text, since folding its case by Unicode
// rules could make two different hosts one, such as "İ" and "i".
func webAddressTarget(raw string) (string, error) {
	parsed, err := openableWebAddress(raw)
	if err != nil {
		return "", err
	}
	if !isPlainASCIIHost(parsed.Hostname()) {
		return "exact|" + raw, nil
	}
	return "address|" + comparedWebAddress(raw, parsed).key(), nil
}

// comparedWebAddress is a parsed address with a plain ASCII host in its compared form.
func comparedWebAddress(raw string, parsed *url.URL) webAddress {
	scheme := strings.ToLower(parsed.Scheme)
	address := webAddress{
		Scheme:      scheme,
		Hostname:    strings.ToLower(parsed.Hostname()),
		Port:        nonDefaultPort(scheme, parsed.Port()),
		Path:        parsed.EscapedPath(),
		HasQuery:    parsed.RawQuery != "" || parsed.ForceQuery,
		Query:       parsed.RawQuery,
		HasFragment: strings.Contains(raw, "#"),
		Fragment:    parsed.EscapedFragment(),
	}
	if address.Path == "" {
		address.Path = "/"
	}
	return address
}

// isPlainASCIIHost reports whether host is only ASCII letters, digits, dots, hyphens and the colons of an IPv6 address:
// a host whose lower case is the same host.
func isPlainASCIIHost(host string) bool {
	for _, char := range []byte(host) {
		isLetterOrDigit := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9')
		if !isLetterOrDigit && char != '.' && char != '-' && char != ':' {
			return false
		}
	}
	return host != ""
}

// key names the address as one string with every component in its own field, for keying the user's answers.
func (w webAddress) key() string {
	encoded, _ := json.Marshal(w)
	return string(encoded)
}

func nonDefaultPort(scheme, port string) string {
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		return ""
	}
	return port
}
