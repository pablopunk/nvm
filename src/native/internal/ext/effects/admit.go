package effects

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// Target is the host's identity of what one effect acts on. The host resolves the extension's argument to a Target
// before it asks and again right before dispatch; the extension never holds one. Key binds the answer and never
// reaches the extension or the question. Label is what the question shows.
type Target struct {
	Key   string
	Label string
	// Covers lists each thing the answer covers, such as each process of a force quit. The question shows them all.
	Covers []string
}

// EveryRunningApp is the target of quitting every running app.
var EveryRunningApp = Target{Key: "apps|every-running", Label: "every running app"}

// Question is what the palette asks before an effect runs. Target is the host's identity of the target the question
// shows, its Target.Key, which the palette never shows: a host gate that asked first binds its answer to it.
type Question struct {
	Action string
	Detail string
	Covers []string
	Target string
}

// Ask shows a question in the palette and returns nil once the user allows it. Any other answer, or none in time, is
// an error that refuses the effect.
type Ask func(ctx context.Context, question Question) error

// Request is one effect an extension asked the host for.
type Request struct {
	Op     Op
	Target Target
	// Resolve finds the target again from the extension's argument right before dispatch.
	Resolve func() (Target, error)
}

// Refusal is a call the policy did not let through. It is a permission failure whose message the palette shows.
type Refusal struct {
	Message string
}

func (r Refusal) Error() string { return r.Message }

func (Refusal) Unwrap() error { return api.ErrPermission }

// consent is one answer, bound to the effect and the target the user was shown.
type consent struct {
	op     Op
	target string
}

// Admit applies the rule of req.Op to one call. A background call of an effect that asks is refused. An effect that
// asks runs only after the user allows it, and only on the target the question showed: Admit resolves the target
// again after the answer and refuses when it changed.
func Admit(ctx context.Context, req Request, ask Ask) error {
	rule := RuleFor(req.Op)
	question := questionFor(rule, req.Target)
	if PresenceOf(ctx) != PresenceUser && !rule.RunsInBackground {
		return Refusal{Message: question.Action + " needs your approval in the palette, so it does not run in the background"}
	}
	if rule.Consent == ConsentNotAsked {
		return nil
	}
	if ask == nil {
		return Refusal{Message: "this host cannot ask for approval, so " + question.Action + " did not run"}
	}
	answer := consent{op: req.Op, target: req.Target.Key}
	if err := ask(ctx, question); err != nil {
		return err
	}
	return dispatchCheck(answer, req)
}

// dispatchCheck resolves the target again and refuses when it is not the one the user allowed.
func dispatchCheck(answer consent, req Request) error {
	if req.Resolve == nil {
		return Refusal{Message: "the target of " + string(req.Op) + " cannot be checked again, so it did not run"}
	}
	current, err := req.Resolve()
	if err != nil {
		return err
	}
	if (consent{op: req.Op, target: current.Key}) != answer {
		return Refusal{Message: req.Target.Label + " changed after you were asked, so nothing ran"}
	}
	return nil
}

// QuestionFor is the question Admit asks before op acts on target. A host gate that asks the user before the call, such
// as the built-in AI's, asks this same question and approves the effect only when Admit asks it again unchanged.
func QuestionFor(op Op, target Target) Question {
	return questionFor(RuleFor(op), target)
}

func questionFor(rule Rule, target Target) Question {
	return Question{Action: rule.Action + " " + target.Label, Detail: rule.Warning, Covers: target.Covers, Target: target.Key}
}
