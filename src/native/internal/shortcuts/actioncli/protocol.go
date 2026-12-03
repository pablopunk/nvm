package actioncli

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// plainVersion is the version of a request without arguments. A request with arguments says argumentsVersion, so an
// instance from before arguments existed refuses it instead of running the action without them.
const (
	plainVersion     = 1
	argumentsVersion = 2
)

// maxMessageBytes caps a request or a response read from the socket.
const maxMessageBytes = 96 << 10

// maxActionIDBytes caps an action ID; registered IDs are far shorter.
const maxActionIDBytes = 1024

// Request asks the running instance to run one registered action, with the named arguments the command line passed.
type Request struct {
	Version   int       `json:"v"`
	Action    string    `json:"action"`
	Arguments Arguments `json:"args,omitempty"`
}

// Arguments are the "--arg name=value" pairs of one run, by name. The running instance checks them against what the
// action declares; this package only bounds their shape.
type Arguments map[string]string

// newRequest is the request for actionID with args, at the oldest version that can carry them.
func newRequest(actionID string, args Arguments) Request {
	if len(args) == 0 {
		return Request{Version: plainVersion, Action: actionID}
	}
	return Request{Version: argumentsVersion, Action: actionID, Arguments: args}
}

// understood reports whether this version can read r: a plain request must not carry arguments.
func (r Request) understood() bool {
	return r.Version == argumentsVersion || r.Version == plainVersion && len(r.Arguments) == 0
}

// Outcome is what the running instance did with a request.
type Outcome string

const (
	// Completed: a noninteractive action ran to its end.
	Completed Outcome = "completed"
	// Started: a noninteractive action started; it reports its own result when it ends.
	Started Outcome = "started"
	// Opened: the action needs the palette, which is now open on it.
	Opened Outcome = "opened"
	// Rejected: no registered action has the ID, or it is unavailable now; nothing ran.
	Rejected Outcome = "rejected"
	// Failed: the action was found but could not run.
	Failed Outcome = "failed"
)

// Response is the running instance's answer to one Request.
type Response struct {
	Outcome Outcome `json:"outcome"`
	Message string  `json:"message,omitempty"`
}

// ErrInvalidActionID reports an action ID that no registered action could have.
var ErrInvalidActionID = errors.New("invalid action ID")

// ValidateActionID refuses an empty or oversized ID and one with control characters, so the ID can be logged and shown
// as it is.
func ValidateActionID(id string) error {
	if id == "" || len(id) > maxActionIDBytes {
		return fmt.Errorf("%w: it must be 1 to %d bytes", ErrInvalidActionID, maxActionIDBytes)
	}
	for _, r := range id {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return fmt.Errorf("%w: it has a control character", ErrInvalidActionID)
		}
	}
	return nil
}

// The bounds of the arguments one request carries. The receiving host applies each action's own, stricter rules.
const (
	maxArguments          = 16
	maxArgumentNameBytes  = 64
	maxArgumentValueBytes = 4096
)

// ErrInvalidArguments reports arguments no action could accept.
var ErrInvalidArguments = errors.New("invalid arguments")

// ValidateArguments refuses more than maxArguments arguments, an empty, oversized or non-printable name, and an
// oversized or non-UTF-8 value.
func ValidateArguments(args Arguments) error {
	if len(args) > maxArguments {
		return fmt.Errorf("%w: at most %d arguments", ErrInvalidArguments, maxArguments)
	}
	for name, value := range args {
		if name == "" || len(name) > maxArgumentNameBytes || strings.ContainsFunc(name, notPrintableNameRune) {
			return fmt.Errorf("%w: the name %q must be 1 to %d printable bytes without = or spaces", ErrInvalidArguments, name, maxArgumentNameBytes)
		}
		if len(value) > maxArgumentValueBytes || !utf8.ValidString(value) {
			return fmt.Errorf("%w: the value of %q must be text of at most %d bytes", ErrInvalidArguments, name, maxArgumentValueBytes)
		}
	}
	return nil
}

func notPrintableNameRune(r rune) bool {
	return r == '=' || unicode.IsSpace(r) || !unicode.IsPrint(r)
}
