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
// --token=VALUE), the value of a credential header passed with -H, -H=, an attached -HName: value or --header, and any bare argument that looks like a
// generated token are masked; flags, paths, URLs and package
// names stay readable. The plan the host runs keeps the real argv.
func MaskedArgs(args []string) []string {
	masked := make([]string, len(args))
	maskNext, headerNext := false, false
	for i, arg := range args {
		switch {
		case headerNext && !strings.HasPrefix(arg, "-"):
			masked[i], headerNext = maskedHeader(arg), false
		case isHeaderFlag(arg):
			masked[i], headerNext = arg, true
		case strings.HasPrefix(arg, "--header="):
			masked[i] = "--header=" + maskedHeader(strings.TrimPrefix(arg, "--header="))
		case strings.HasPrefix(arg, "-H="):
			masked[i] = "-H=" + maskedHeader(strings.TrimPrefix(arg, "-H="))
		case strings.HasPrefix(arg, "-H") && len(arg) > 2:
			masked[i] = "-H" + maskedHeader(strings.TrimPrefix(arg, "-H"))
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

func isHeaderFlag(arg string) bool {
	return arg == "-H" || arg == "--header"
}

// credentialHeaderWords mark a header value that holds a credential.
var credentialHeaderWords = []string{"auth", "bearer", "token", "key", "secret", "cookie", "password"}

// maskedHeader keeps a header's name and masks its value when the name or the value names a credential.
func maskedHeader(header string) string {
	name, _, hasValue := strings.Cut(header, ":")
	lower := strings.ToLower(header)
	for _, word := range credentialHeaderWords {
		if strings.Contains(lower, word) {
			if hasValue {
				return strings.TrimSpace(name) + ": " + MaskedArgMark
			}
			return MaskedArgMark
		}
	}
	return header
}
