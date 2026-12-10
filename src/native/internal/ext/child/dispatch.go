package child

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// maxFailureMessage bounds the text a failure carries to the host. Interpreter errors can be long.
const maxFailureMessage = 2 << 10

// answer runs one request and returns its response. A panic inside extension code is recovered here and
// reported as an internal failure with a reference; the child stays alive for the next request.
func (e *extension) answer(req protocol.Request) (response protocol.Response) {
	response.ID = req.ID
	defer func() {
		if recovered := recover(); recovered != nil {
			response = protocol.Response{ID: req.ID, Failure: PanicFailure(recovered)}
		}
	}()
	data, err := e.dispatch(req)
	if refused, ok := err.(protocol.RefusedArguments); ok {
		failure := refused.Failure()
		failure.Message = truncate(failure.Message)
		response.Failure = &failure
		return response
	}
	if err != nil {
		failure := api.FailureOf(err)
		failure.Message = truncate(failure.Message)
		response.Failure = &failure
		response.Data = data
		return response
	}
	response.Data = data
	return response
}

// dispatch maps a method to its entry point and returns the JSON of the result.
func (e *extension) dispatch(req protocol.Request) (json.RawMessage, error) {
	if e.program != (req.Method == protocol.MethodProgram) {
		return nil, fmt.Errorf("this child does not serve %q: %w", req.Method, api.ErrInvalidInput)
	}
	switch req.Method {
	case protocol.MethodProgram:
		return e.runProgram()
	case protocol.MethodCommands:
		return e.encode(protocol.MethodCommands, e.contextArgument(api.LaunchContext{}))
	case protocol.MethodRoot:
		return e.encode(protocol.MethodRoot, e.contextArgument(api.LaunchContext{}))
	case protocol.MethodSearch:
		return e.encode(protocol.MethodSearch, e.contextArgument(api.LaunchContext{}), reflect.ValueOf(req.Query))
	case protocol.MethodRun:
		return e.runAction(req.Invocation)
	case protocol.MethodLoad:
		return e.loadItems(req.Invocation)
	case protocol.MethodMenuBars:
		return e.encode(protocol.MethodMenuBars, e.contextArgument(api.LaunchContext{}))
	case protocol.MethodMenuBarTriggers:
		return e.encode(protocol.MethodMenuBarTriggers)
	case protocol.MethodWidgets:
		return e.encode(protocol.MethodWidgets, e.contextArgument(api.LaunchContext{}))
	case protocol.MethodRestoreWindow:
		return e.restoreWindow(req.Invocation)
	case protocol.MethodAITool, protocol.MethodDescribeAITool:
		call := protocol.AIToolCallOf(req.Invocation)
		return e.encode(req.Method, e.contextArgument(api.LaunchContext{}), reflect.ValueOf(call))
	}
	return nil, fmt.Errorf("unknown method %q: %w", req.Method, api.ErrInvalidInput)
}

// runAction passes the invocation to RunAction as the api.Invocation value it declares.
func (e *extension) runAction(invocation *api.Invocation) (json.RawMessage, error) {
	in := api.Invocation{}
	if invocation != nil {
		in = *invocation
	}
	in, err := e.acceptLaunchArguments(in)
	if err != nil {
		return nil, err
	}
	return e.encode(protocol.MethodRun, e.contextArgument(in.Launch), reflect.ValueOf(in))
}

// acceptLaunchArguments checks a run's command line arguments against the commands this very child lists, so the
// declarations that decide are those of the code about to run.
func (e *extension) acceptLaunchArguments(in api.Invocation) (api.Invocation, error) {
	if len(in.Launch.Arguments) == 0 {
		return in, nil
	}
	if _, handles := e.functions[protocol.MethodRun]; !handles {
		return in, fmt.Errorf("extension does not implement %s: %w", protocol.MethodRun, api.ErrNotAvailable)
	}
	var commands []api.Command
	listed, err := e.encode(protocol.MethodCommands, e.contextArgument(api.LaunchContext{}))
	if err != nil || json.Unmarshal(listed, &commands) != nil {
		return in, protocol.RefusedArguments{Reason: errors.New("arguments refused: the extension lists no commands")}
	}
	accepted, err := in.WithAcceptedArguments(commands)
	if err != nil {
		return in, protocol.RefusedArguments{Reason: err}
	}
	_ = e.base.link.Call(protocol.ServiceRun, protocol.OpArgumentsAccepted, nil, nil)
	return accepted, nil
}

// loadItems passes the loader named by the invocation to LoadItems. The loader id travels in Ref.ID.
func (e *extension) loadItems(invocation *api.Invocation) (json.RawMessage, error) {
	loader := ""
	if invocation != nil {
		loader = invocation.Ref.ID
	}
	return e.encode(protocol.MethodLoad, e.contextArgument(api.LaunchContext{}), reflect.ValueOf(loader))
}

// restoreWindow passes the restore key of the invocation to RestoreWindow, which returns the window's fresh view.
func (e *extension) restoreWindow(invocation *api.Invocation) (json.RawMessage, error) {
	key := ""
	if invocation != nil {
		key = invocation.Ref.ID
	}
	return e.encode(protocol.MethodRestoreWindow, e.contextArgument(api.LaunchContext{}), reflect.ValueOf(key))
}

// encode calls an entry point and marshals its first result. Results are JSON before they leave the child, so
// the host validates wire data and never sees interpreter values.
func (e *extension) encode(method string, args ...reflect.Value) (json.RawMessage, error) {
	out, err := e.invoke(method, args...)
	if err != nil && (method != protocol.MethodRun || len(out) == 0) {
		return nil, err
	}
	callErr := err
	if len(out) == 0 {
		return json.RawMessage("null"), nil
	}
	data, err := json.Marshal(out[0].Interface())
	if err != nil {
		return nil, fmt.Errorf("%s returned data that cannot be encoded: %w", method, err)
	}
	return data, callErr
}

// PanicFailure reports a recovered panic. The message names the panic and never the arguments; the reference
// is random so a support request can name one incident.
func PanicFailure(recovered any) *api.Failure {
	return &api.Failure{
		Code:      api.CodeInternal,
		Message:   truncate(fmt.Sprintf("extension panicked: %v", recovered)),
		Reference: newReference(),
	}
}

func newReference() string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "ext-panic-unknown"
	}
	return "ext-panic-" + hex.EncodeToString(raw[:])
}

func truncate(text string) string {
	if len(text) <= maxFailureMessage {
		return text
	}
	return text[:maxFailureMessage] + "..."
}
