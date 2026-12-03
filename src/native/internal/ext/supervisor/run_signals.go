package supervisor

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// answerRunSignal answers a child's signal about the request it is running. The acceptance of command line arguments
// reaches whoever started the run only for the active request when it carries arguments, and only once. It is the
// extension's word that it accepted them, not a proof the host checked.
func (r *Runtime) answerRunSignal(ctx context.Context, child *childProcess, req protocol.Request, call protocol.ServiceCall, acknowledged *bool) error {
	reply := protocol.ServiceReply{ReplyTo: call.CallID}
	if forwardsArgumentsAcceptance(req, call, acknowledged) {
		protocol.ReportArgumentsAccepted(ctx)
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

// forwardsArgumentsAcceptance reports whether call is the first acceptance signal of req, a run with arguments, and
// marks it seen.
func forwardsArgumentsAcceptance(req protocol.Request, call protocol.ServiceCall, acknowledged *bool) bool {
	if call.Op != protocol.OpArgumentsAccepted || !carriesArguments(req) || *acknowledged {
		return false
	}
	*acknowledged = true
	return true
}

func carriesArguments(req protocol.Request) bool {
	return req.Method == protocol.MethodRun && req.Invocation != nil && len(req.Invocation.Launch.Arguments) != 0
}

// reportArgumentsEnd reports, for a run with arguments, that its request ended with failure or err. The request
// lifecycle is the only place that knows whether the extension accepted the arguments first, which makes a later
// report a no-op; any other end means the handler never ran.
func reportArgumentsEnd(ctx context.Context, req protocol.Request, failure *api.Failure, err error) {
	if carriesArguments(req) {
		protocol.ReportArgumentsEnded(ctx, protocol.FailureOfCall(failure, err))
	}
}
