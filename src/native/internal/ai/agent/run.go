package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pablopunk/nvm/native/internal/safego"
)

// run executes one checked call under the panic guard and the tool timeout, then caps what the model reads. A tool
// that outlives its deadline is reported as timed out; a panic is reported as a failed tool, never as a crash. The
// diagnostics report of a failure, which can leave the device, holds codes only: a tool's words can quote what it read.
func (r *turnRun) run(tool Tool, arguments json.RawMessage, info CallInfo) callResult {
	var result Result
	err := safego.Run("agent.tool."+tool.Name, func(ctx context.Context) error {
		output, err := tool.Run(ctx, arguments)
		result = output
		return err
	}, safego.WithContext(r.toolContext(tool, info)), safego.WithClock(r.setup.Clock), safego.WithTimeout(r.toolTimeout(tool)),
		safego.WithCodeOnlyReports())
	outcome := r.classify(result, err, r.outputLimit(tool))
	if outcome.status != CallCancelled && (tool.ReadsPrivateData || result.Private) {
		r.private.MarkReadFrom(result.PrivateSources...)
		outcome.private = true
	}
	return outcome
}

// toolContext is what a tool runs under: the turn's context, the port for its nested calls, the turn's answers, its
// record of private data read and the handles it issued.
func (r *turnRun) toolContext(tool Tool, info CallInfo) context.Context {
	steps := &callScope{run: r, parent: info, stepsArePrivate: tool.ReadsPrivateData}
	return WithHandles(WithPrivateData(WithAnswers(WithSubCalls(r.ctx, steps), &r.answers), &r.private), &r.handles)
}

// toolTimeout is the wall-clock limit of a tool's run: its own, the turn's default, or none for a tool that bounds its
// own active time and waits for the user's answers inside the call.
func (r *turnRun) toolTimeout(tool Tool) time.Duration {
	switch {
	case tool.Timeout < 0:
		return 0
	case tool.Timeout > 0:
		return tool.Timeout
	}
	return r.setup.ToolTimeout
}

// outputLimit is the most text of one result the model reads: the tool's own limit, or the turn's.
func (r *turnRun) outputLimit(tool Tool) int {
	if tool.MaxOutputBytes > 0 {
		return tool.MaxOutputBytes
	}
	return r.setup.MaxOutputBytes
}

// classify turns a tool's return into the call's outcome, keeping at most limit bytes of its text.
func (r *turnRun) classify(result Result, err error, limit int) callResult {
	var panicked *safego.PanicError
	switch {
	case r.ctx.Err() != nil:
		return callResult{status: CallCancelled, result: abandonedResult, outcome: "Stopped before it ran"}
	case err == nil:
		outcome := result.Outcome
		if outcome == "" {
			outcome = "Done"
		}
		if result.Failed {
			return callResult{status: CallFailed, result: capUTF8(result.Text, limit), outcome: outcome}
		}
		return callResult{status: CallRan, result: capUTF8(result.Text, limit), outcome: outcome, pictures: r.picturesFor(result)}
	case errors.As(err, &panicked):
		return callResult{status: CallFailed, result: "the tool failed unexpectedly", outcome: "Failed unexpectedly"}
	case errors.Is(err, context.DeadlineExceeded):
		return callResult{status: CallFailed, result: fmt.Sprintf("tool timed out after %s", r.setup.ToolTimeout), outcome: "Timed out"}
	}
	return callResult{status: CallFailed, result: "tool failed: " + err.Error(), outcome: "Failed: " + err.Error()}
}
