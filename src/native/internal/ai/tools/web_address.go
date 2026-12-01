package tools

import (
	"encoding/json"
	"net/url"
	"strings"
)

// webAddress is the form two web addresses are compared in, one field per component, so no component can spill into
// another: an IPv6 host such as [::1:8080] never reads as the host ::1 on port 8080. Scheme and host are in lower case,
// the default port is dropped and an empty path is "/". The query and fragment are kept as written, and an empty query
// or fragment ("?" or "#" with nothing after it) is kept apart from none.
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

// normalizedWebAddress is raw in its compared form. An address with a user name, without a host, or that is not http or
// https, has no normalized form, so it never matches.
func normalizedWebAddress(raw string) (webAddress, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || parsed.Host == "" {
		return webAddress{}, false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return webAddress{}, false
	}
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
	return address, address.Hostname != ""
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

// webAddressResource names the address an open_url call opens, for keying the user's refusal of it.
func webAddressResource(args json.RawMessage) (string, bool) {
	var in linkArgs
	if json.Unmarshal(args, &in) != nil {
		return "", false
	}
	address, ok := normalizedWebAddress(in.URL)
	return address.key(), ok
}
