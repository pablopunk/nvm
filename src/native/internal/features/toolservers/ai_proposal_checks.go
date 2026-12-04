package toolservers

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// The checks of this file are stricter than an import's: an import moves a literal credential to the keychain, while
// the AI may never carry one at all. A credential reaches a server only through MCP Servers' masked prompt.

// schemeAndPlaceholder is a sensitive header value that names an auth scheme before one placeholder, such as
// "Bearer ${secret:api-key}". Any other literal next to a placeholder is refused.
var schemeAndPlaceholder = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,19} \$\{[^}]+\}$`)

// checkProposalCredentials refuses a proposal that carries anything that looks like a credential: a credential-bearing
// argument (as MaskedArgs would mask it), a sensitive env or header value that is not only placeholders, any value that
// looks like a generated token, and a URL whose query holds a value that is not a placeholder.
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
		if err := checkProposalValue("header "+name, value, isSecretHeaderName(name), allowedHeaderForm(name)); err != nil {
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

// checkProposalQuery refuses a URL whose query holds a value other than one placeholder.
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
		for _, value := range list {
			if value != "" && !isOnlyPlaceholders(value) {
				return fmt.Errorf("%w (the URL's query value of %q)", ErrProposalCredentialValue, key)
			}
		}
	}
	return nil
}

// allowedHeaderForm is the form a sensitive header may take: an authorization header may name its scheme before one
// placeholder ("Bearer ${secret:k}"); any other sensitive header is placeholders only.
func allowedHeaderForm(name string) func(string) bool {
	lower := strings.ToLower(name)
	if lower == "authorization" || lower == "proxy-authorization" {
		return isPlaceholderWithScheme
	}
	return isOnlyPlaceholders
}

// isOnlyPlaceholders reports a value made of ${secret:} and ${env:} placeholders and nothing else.
func isOnlyPlaceholders(value string) bool {
	references, err := parseReferences(value)
	return err == nil && len(references) > 0 && strings.TrimSpace(referencePattern.ReplaceAllString(value, "")) == ""
}

// isPlaceholderWithScheme reports placeholders only, or one auth scheme word before one placeholder.
func isPlaceholderWithScheme(value string) bool {
	if isOnlyPlaceholders(value) {
		return true
	}
	references, err := parseReferences(value)
	return err == nil && len(references) == 1 && schemeAndPlaceholder.MatchString(value)
}
