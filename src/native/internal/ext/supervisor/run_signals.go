package supervisor

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// answerRunSignal answers a child's signal about the request it is running. The acceptance of command line arguments
// reaches whoever started the run only for a run that carries arguments, so a child cannot claim it for any other.
func (r *Runtime) answerRunSignal(ctx context.Context, child *childProcess, req protocol.Request, call protocol.ServiceCall) error {
	reply := protocol.ServiceReply{ReplyTo: call.CallID}
	if call.Op == protocol.OpArgumentsAccepted && carriesArguments(req) {
		protocol.NoteArgumentsAccepted(ctx)
	} else {
		reply.Failure = &api.Failure{Code: api.CodeInvalid, Message: "this request does not take that signal"}
	}
	line, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	if err := child.proc.WriteLine(line); err != nil {
		return r.failChild(child, api.CodeInternal, "cannot answer a run signal: "+err.Error())
	}
	return nil
}

func carriesArguments(req protocol.Request) bool {
	return req.Method == protocol.MethodRun && req.Invocation != nil && len(req.Invocation.Launch.Arguments) != 0
}
