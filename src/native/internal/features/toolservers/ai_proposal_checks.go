package toolservers

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// The checks of this file are stricter than an import's: an import moves a literal credential to the keychain, while
// the AI may never carry one at all. A credential reaches a server only through MCP Servers' masked prompt.

// schemeAndSecret is the one form in which a literal may sit next to a placeholder: an Authorization value that names
// its scheme before one secret slot, such as "Bearer ${secret:api-key}".
var schemeAndSecret = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,19} \$\{secret:[^}]+\}$`)

// checkProposalCredentials refuses a proposal that carries anything that looks like a credential: a credential-bearing
// argument (as MaskedArgs would mask it), a sensitive env or header value that is not only placeholders, any value that
// looks like a generated token, and a URL query that names a credential or holds a placeholder or token-like value.
func checkProposalCredentials(proposal ProposedServer) error {
	for i, masked := range MaskedArgs(proposal.Args) {
		if masked != proposal.Args[i] {
			return fmt.Errorf("%w (argument %d)", ErrProposalCredentialValue, i+1)
		}
	}
	for name, value := range proposal.Env {
		if err := checkProposalValue("env "+name, value, isSecretEnvName(name), isOnlyPlaceholders); err != nil {
			return err
		}
	}
	for name, value := range proposal.Headers {
		sensitive := isSecretHeaderName(name) || namesCredential(name)
		if err := checkProposalValue("header "+name, value, sensitive, allowedHeaderForm(name)); err != nil {
			return err
		}
	}
	return checkProposalQuery(proposal.URL)
}

// checkProposalValue refuses a sensitive value that is not placeholders in its allowed form, a value whose placeholders
// do not parse, and a literal part that looks like a generated token.
func checkProposalValue(sink, value string, sensitive bool, allowed func(string) bool) error {
	if _, err := parseReferences(value); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrInvalidConfig, sink, err)
	}
	if sensitive && value != "" && !allowed(value) {
		return fmt.Errorf("%w (%s)", ErrProposalCredentialValue, sink)
	}
	for _, part := range strings.Fields(referencePattern.ReplaceAllString(value, " ")) {
		if looksLikeToken(part) {
			return fmt.Errorf("%w (%s)", ErrProposalCredentialValue, sink)
		}
	}
	return nil
}

// checkProposalQuery refuses a query key that names a credential and any query value that holds a placeholder or looks
// like a token. A launch plan never substitutes into the URL, so a placeholder there would be sent as it is written.
func checkProposalQuery(raw string) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%w: the URL cannot be read", ErrInvalidConfig)
	}
	values, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return fmt.Errorf("%w: the URL's query cannot be read", ErrInvalidConfig)
	}
	for key, list := range values {
		if namesCredential(key) {
			return fmt.Errorf("%w (the URL's query key %q)", ErrProposalCredentialValue, key)
		}
		for _, value := range list {
			if referencePattern.MatchString(value) || looksLikeToken(value) {
				return fmt.Errorf("%w (the URL's query value of %q)", ErrProposalCredentialValue, key)
			}
		}
	}
	return nil
}

// allowedHeaderForm is the form a sensitive header may take: Authorization may name its scheme before one secret slot
// ("Bearer ${secret:k}"); any other sensitive header, Proxy-Authorization included, is placeholders only.
func allowedHeaderForm(name string) func(string) bool {
	if strings.EqualFold(name, "authorization") {
		return isPlaceholderWithScheme
	}
	return isOnlyPlaceholders
}

// isOnlyPlaceholders reports a value made of ${secret:} and ${env:} placeholders and nothing else.
func isOnlyPlaceholders(value string) bool {
	references, err := parseReferences(value)
	return err == nil && len(references) > 0 && strings.TrimSpace(referencePattern.ReplaceAllString(value, "")) == ""
}

// isPlaceholderWithScheme reports placeholders only, or one auth scheme word before one secret slot.
func isPlaceholderWithScheme(value string) bool {
	if isOnlyPlaceholders(value) {
		return true
	}
	references, err := parseReferences(value)
	return err == nil && len(references) == 1 && schemeAndSecret.MatchString(value)
}
