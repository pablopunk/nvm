package toolservers

import (
	"fmt"
	"strings"
)

// headerTokenSymbols are the symbols HTTP allows in a header name besides letters and digits.
const headerTokenSymbols = "!#$%&'*+-.^_`|~"

// validSinkName checks a sink name before anything is written for it: an HTTP header name must be a token, and an
// environment variable name must be non-empty and hold neither '=' nor NUL.
func validSinkName(sink Sink) error {
	switch sink.Kind {
	case SinkHeader:
		if !isHeaderToken(sink.Name) {
			return fmt.Errorf("%w: %q is not a valid header name", ErrInvalidConfig, sink.Name)
		}
	case SinkEnv:
		if sink.Name == "" || strings.ContainsAny(sink.Name, "=\x00") {
			return fmt.Errorf("%w: %q is not a valid environment variable name", ErrInvalidConfig, sink.Name)
		}
	}
	return nil
}

func isHeaderToken(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		isAlphanumeric := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !isAlphanumeric && !strings.ContainsRune(headerTokenSymbols, r) {
			return false
		}
	}
	return true
}
