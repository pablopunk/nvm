package actioncli

import (
	"encoding/json"
	"fmt"
	"strings"
)

// argFlag names one argument of a run: "--arg name=value" or "--arg=name=value".
const argFlag = "--arg"

// parseRunArguments reads the words after the action ID. Only argFlag pairs are allowed, each name at most once.
func parseRunArguments(words []string) (Arguments, error) {
	var args Arguments
	for i := 0; i < len(words); i++ {
		pair, inline := strings.CutPrefix(words[i], argFlag+"=")
		if !inline {
			if words[i] != argFlag || i+1 == len(words) {
				return nil, fmt.Errorf("%w: expected %s <name>=<value>, got %q", ErrInvalidArguments, argFlag, words[i])
			}
			i++
			pair = words[i]
		}
		name, value, ok := strings.Cut(pair, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("%w: %q is not <name>=<value>", ErrInvalidArguments, pair)
		}
		if _, repeated := args[name]; repeated {
			return nil, fmt.Errorf("%w: %q is given twice", ErrInvalidArguments, name)
		}
		if args == nil {
			args = Arguments{}
		}
		args[name] = value
	}
	return args, nil
}

// fitsOneMessage refuses a request the running instance would cut short.
func fitsOneMessage(r Request) error {
	encoded, err := json.Marshal(r)
	if err != nil || len(encoded) >= maxMessageBytes {
		return fmt.Errorf("%w: the request is larger than %d bytes", ErrInvalidArguments, maxMessageBytes)
	}
	return nil
}
