package toolservers

import (
	"strconv"
	"strings"
)

// maxServerIDLength is the longest server id, which also names its keychain items.
const maxServerIDLength = 24

// SlugServerID turns an imported server key into an id of lower-case letters, digits and dashes, at most 24 long.
func SlugServerID(key string) string {
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(key) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case !lastDash:
			b.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > maxServerIDLength {
		slug = strings.TrimRight(slug[:maxServerIDLength], "-")
	}
	if slug == "" {
		return "server"
	}
	return slug
}

// uniqueServerID returns base, or base-2, base-3 and so on, whichever is not taken, kept within the length limit.
func uniqueServerID(base string, taken map[string]bool) string {
	if !taken[base] {
		return base
	}
	for n := 2; ; n++ {
		suffix := "-" + strconv.Itoa(n)
		stem := base
		if len(stem)+len(suffix) > maxServerIDLength {
			stem = strings.TrimRight(stem[:maxServerIDLength-len(suffix)], "-")
		}
		if candidate := stem + suffix; !taken[candidate] {
			return candidate
		}
	}
}
