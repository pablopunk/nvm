package real

import (
	"fmt"
	"strings"
)

// cmdShimMetacharacters are what cmd.exe interprets inside a command line even within quotes, or what ends a quoted
// argument: expansion (% and, with delayed expansion, !), escapes, redirection, chaining and quotes.
const cmdShimMetacharacters = "&|<>^%!\"\r\n"

// encodeCmdShimArgument encodes one argument of a .cmd or .bat shim so the script receives it unchanged: an argument
// with a space, tab or one of cmd's separators is quoted. An argument cmd.exe would read differently than given is
// refused instead of escaped.
func encodeCmdShimArgument(arg string) (string, error) {
	if strings.ContainsAny(arg, cmdShimMetacharacters) || strings.ContainsFunc(arg, isControlRune) {
		return "", fmt.Errorf("the argument %q holds characters a Windows shim cannot receive unchanged", arg)
	}
	if arg == "" || strings.ContainsAny(arg, " \t,;=()") {
		return `"` + arg + `"`, nil
	}
	return arg, nil
}

func isControlRune(r rune) bool {
	return r < 0x20 || r == 0x7f
}

// cmdShimCommandLine is the full command line that runs a shim through the command interpreter with its arguments.
func cmdShimCommandLine(interpreter, shim string, args []string) (string, error) {
	if _, err := encodeCmdShimArgument(shim); err != nil {
		return "", err
	}
	parts := []string{`"` + shim + `"`}
	for _, arg := range args {
		encoded, err := encodeCmdShimArgument(arg)
		if err != nil {
			return "", err
		}
		parts = append(parts, encoded)
	}
	return `"` + interpreter + `" /d /s /c "` + strings.Join(parts, " ") + `"`, nil
}
