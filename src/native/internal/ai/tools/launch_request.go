package tools

import (
	"regexp"
	"strings"
)

// launchRequest is the one link or app the user's current message asks to open in plain words.
type launchRequest struct {
	url *webAddress
	app string
}

// plainLaunchRequest is a whole message that only asks to open one thing, such as "open github.com" or "Open Safari.".
// A message that says anything more, such as a negation or a second instruction, does not match. The last group is the
// punctuation after the target, which an explicit address must not have.
var plainLaunchRequest = regexp.MustCompile(`(?i)^(?:please\s+)?(?:open|launch|start|visit|go to)\s+([^\s,;!"'` + "`" + `]+(?: [^\s,;!"'` + "`" + `]+){0,3}?)(?:\s+please)?([.!]*)$`)

// webAddressWithoutScheme is a host name with at least one dot, an optional port and an optional path or query.
var webAddressWithoutScheme = regexp.MustCompile(`(?i)^[a-z0-9-]+(?:\.[a-z0-9-]+)+(?::\d+)?(?:[/?#]\S*)?$`)

// launchRequestIn reads the user's current message. It reports false for anything but one plain request to open one
// link or app. An address is taken exactly as written, closing dots included, so a sentence's full stop never grants an
// address the user did not write, and an address followed by other punctuation grants nothing.
func launchRequestIn(message string) (launchRequest, bool) {
	match := plainLaunchRequest.FindStringSubmatch(strings.TrimSpace(message))
	if match == nil {
		return launchRequest{}, false
	}
	target, closing := match[1], match[2]
	if address, isAddress := requestedWebAddress(target); isAddress {
		normalized, ok := normalizedWebAddress(address)
		return launchRequest{url: &normalized}, ok && closing == ""
	}
	app := strings.TrimRight(target, ".")
	return launchRequest{app: app}, app != ""
}

// requestedWebAddress is the target as a full web address when it names one; a bare host gets https.
func requestedWebAddress(target string) (string, bool) {
	if strings.Contains(target, "://") {
		return target, true
	}
	if strings.HasSuffix(strings.ToLower(target), ".app") || !webAddressWithoutScheme.MatchString(target) {
		return "", false
	}
	return "https://" + target, true
}
