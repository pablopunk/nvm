package toolservers

import (
	"fmt"
	"regexp"
	"strings"
)

// ReferenceKind is where a referenced value comes from.
type ReferenceKind string

// Reference kinds: a keychain slot of the server, or an environment variable the user bound for the server. The app's
// own environment is never a source.
const (
	ReferenceSecret ReferenceKind = "secret"
	ReferenceEnv    ReferenceKind = "env"
)

// Reference is one ${secret:<slot>} or ${env:<NAME>} inside a config value.
type Reference struct {
	Kind ReferenceKind `json:"kind"`
	Name string        `json:"name"`
}

func (r Reference) String() string {
	return "${" + string(r.Kind) + ":" + r.Name + "}"
}

// referencePattern finds every ${...} placeholder; referenceNamePattern is what a slot or variable name may be.
var (
	referencePattern     = regexp.MustCompile(`\$\{([^}]*)\}`)
	referenceNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
)

// parseReferences returns the references in value, in order. A placeholder of another kind or a bad name is an error,
// so a typo never sends the placeholder text as a credential.
func parseReferences(value string) ([]Reference, error) {
	var references []Reference
	for _, match := range referencePattern.FindAllStringSubmatch(value, -1) {
		kind, name, ok := strings.Cut(match[1], ":")
		reference := Reference{Kind: ReferenceKind(kind), Name: name}
		if !ok || (reference.Kind != ReferenceSecret && reference.Kind != ReferenceEnv) || !referenceNamePattern.MatchString(name) {
			return nil, fmt.Errorf("%w: unsupported placeholder %q", ErrInvalidConfig, match[0])
		}
		references = append(references, reference)
	}
	return references, nil
}

// substituteReferences replaces each reference in template with its resolved value.
func substituteReferences(template string, values map[Reference]string) string {
	return referencePattern.ReplaceAllStringFunc(template, func(placeholder string) string {
		kind, name, _ := strings.Cut(placeholder[2:len(placeholder)-1], ":")
		return values[Reference{Kind: ReferenceKind(kind), Name: name}]
	})
}

// secretEnvSuffixes are the endings of environment variable names that hold a credential.
var secretEnvSuffixes = []string{"TOKEN", "KEY", "SECRET", "PASSWORD"}

// isSecretEnvName reports whether an environment variable of that name holds a credential.
func isSecretEnvName(name string) bool {
	upper := strings.ToUpper(name)
	for _, suffix := range secretEnvSuffixes {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	return false
}

// isSecretHeaderName reports whether a header of that name holds a credential.
func isSecretHeaderName(name string) bool {
	lower := strings.ToLower(name)
	return lower == "authorization" || lower == "proxy-authorization" || strings.HasSuffix(lower, "-key") ||
		strings.HasSuffix(lower, "-token") || lower == "cookie"
}
