package toolservers

import (
	"strings"
	"unicode"
)

// MaskedArgMark replaces an argument value that looks like a credential.
const MaskedArgMark = "••••"

// credentialFlagWords mark a flag whose value is a credential, such as --api-key or --auth-token.
var credentialFlagWords = []string{"key", "token", "secret", "password", "passwd", "auth", "credential", "bearer"}

// minTokenLikeLength is the shortest bare argument masked for looking like a generated token.
const minTokenLikeLength = 20

// MaskedArgs is argv as the host shows it to an extension: the value of a credential flag (--api-key VALUE,
// --token=VALUE) and any bare argument that looks like a generated token are masked; flags, paths, URLs and package
// names stay readable. The plan the host runs keeps the real argv.
func MaskedArgs(args []string) []string {
	masked := make([]string, len(args))
	maskNext := false
	for i, arg := range args {
		switch {
		case maskNext && !strings.HasPrefix(arg, "-"):
			masked[i], maskNext = MaskedArgMark, false
		case strings.HasPrefix(arg, "-"):
			name, _, hasValue := strings.Cut(arg, "=")
			masked[i], maskNext = arg, isCredentialFlag(name) && !hasValue
			if hasValue && isCredentialFlag(name) {
				masked[i] = name + "=" + MaskedArgMark
			}
		case looksLikeToken(arg):
			masked[i], maskNext = MaskedArgMark, false
		default:
			masked[i], maskNext = arg, false
		}
	}
	return masked
}

func isCredentialFlag(flag string) bool {
	lower := strings.ToLower(strings.TrimLeft(flag, "-"))
	for _, word := range credentialFlagWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// looksLikeToken reports a long run of letters, digits and token punctuation that mixes letters and digits and has no
// path, URL, package or version shape.
func looksLikeToken(arg string) bool {
	if len(arg) < minTokenLikeLength || strings.ContainsAny(arg, "/\\@:. ") {
		return false
	}
	var letters, digits bool
	for _, r := range arg {
		switch {
		case unicode.IsLetter(r):
			letters = true
		case unicode.IsDigit(r):
			digits = true
		case r != '-' && r != '_' && r != '=' && r != '+':
			return false
		}
	}
	return letters && digits
}
