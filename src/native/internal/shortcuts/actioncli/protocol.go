package actioncli

import (
	"errors"
	"fmt"
	"unicode"

	"github.com/pablopunk/nvm/native/internal/ext/api"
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

// understood reports whether this version can read r: a plain request carries no arguments, and a request at the
// arguments version carries at least one.
func (r Request) understood() bool {
	if r.Version == argumentsVersion {
		return len(r.Arguments) != 0
	}
	return r.Version == plainVersion && r.Arguments == nil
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
	// Unconfirmed: a run with arguments was handed to its extension, which did not confirm in time that it accepted them
	// and started. It may or may not run.
	Unconfirmed Outcome = "unconfirmed"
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

// The bounds of the arguments one request carries, the ones every extension command shares. The extension that runs
// the command applies its own declarations.
const (
	maxArguments          = api.MaxCommandArguments
	maxArgumentValueBytes = api.MaxCommandArgumentValueBytes
)

// ErrInvalidArguments reports arguments no action could accept.
var ErrInvalidArguments = errors.New("invalid arguments")

// ValidateArguments refuses arguments outside the bounds every command shares: too many, a name no command could
// declare, and an oversized or non-text value.
func ValidateArguments(args Arguments) error {
	if err := (api.LaunchContext{Arguments: args}).CheckArgumentBounds(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidArguments, err)
	}
	return nil
}
