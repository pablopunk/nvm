package toolservers

import (
	"regexp"
	"strings"
	"unicode"
)

// MaskedArgMark replaces an argument value that looks like a credential.
const MaskedArgMark = "••••"

// credentialWords mark a name that carries a credential: a flag such as --api-key, a header such as X-Session or a
// query key. Argument masking and the AI proposal checks share this one list, so they cannot drift apart.
var credentialWords = []string{"key", "token", "secret", "password", "passwd", "auth", "credential", "bearer", "cookie", "session"}

// namesCredential reports whether a flag, header or query key name holds one of credentialWords.
func namesCredential(name string) bool {
	lower := strings.ToLower(name)
	for _, word := range credentialWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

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
		case maskNext && !strings.HasPrefix(arg, "-"):
			masked[i], maskNext = MaskedArgMark, false
		case strings.HasPrefix(arg, "-"):
			name, _, hasValue := strings.Cut(arg, "=")
			masked[i], maskNext = arg, isCredentialFlag(name) && !hasValue
			switch {
			case hasValue && isCredentialFlag(name):
				masked[i] = name + "=" + MaskedArgMark
			case isAttachedHeader(arg):
				masked[i], maskNext = maskedAttachedHeader(arg), false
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
	return namesCredential(strings.TrimLeft(flag, "-"))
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

// maskedHeader keeps a header's name and masks its value when the name or the value names a credential.
func maskedHeader(header string) string {
	name, _, hasValue := strings.Cut(header, ":")
	if !namesCredential(header) {
		return header
	}
	if hasValue {
		return strings.TrimSpace(name) + ": " + MaskedArgMark
	}
	return MaskedArgMark
}

// attachedHeaderPattern is a -H with the header attached: -HName: value or -H=Name: value.
var attachedHeaderPattern = regexp.MustCompile(`^-H=?[A-Za-z0-9-]+:`)

// isAttachedHeader reports an attached header. A flag such as -HTTP-PASSWD=value is not one; the credential-flag
// matcher handles it first.
func isAttachedHeader(arg string) bool {
	return attachedHeaderPattern.MatchString(arg)
}

func maskedAttachedHeader(arg string) string {
	prefix := "-H"
	if strings.HasPrefix(arg, "-H=") {
		prefix = "-H="
	}
	return prefix + maskedHeader(strings.TrimPrefix(arg, prefix))
}
