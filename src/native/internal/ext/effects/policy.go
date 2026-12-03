// Package effects is the host's execution policy for desktop effects: what an extension may make the computer do to
// other apps, and when the user must allow it first. Every desktop effect a host service performs for an extension
// asks Admit right before it reaches the operating system. The policy belongs to the host: an extension cannot answer,
// skip or widen a question, and it never holds the target an answer binds.
//
// Layer: ext. The package imports api and protocol.
package effects

// Op names one desktop effect the host performs for an extension. New desktop effects, such as input and
// accessibility actions, add their op and rule here and reach the operating system only through Admit.
type Op string

const (
	OpQuitApp      Op = "apps.quit"
	OpForceQuitApp Op = "apps.force-quit"
	OpHideApp      Op = "apps.hide"
	OpQuitAllApps  Op = "apps.quit-all"
)

// Consent says when the user must allow an effect.
type Consent int

const (
	// ConsentAskEveryTime asks the user in the palette before each call, and binds the answer to that call's effect
	// and target. It is the rule of an op without one.
	ConsentAskEveryTime Consent = iota
	// ConsentNotAsked runs the effect without a question: the extension's declared capability is its permission.
	ConsentNotAsked
)

// Rule is the policy of one op.
type Rule struct {
	Consent Consent
	// RunsInBackground lets the effect run when the user is not present, such as from a job or a trigger. An effect
	// that asks never does: nobody is there to answer, and it is refused rather than allowed.
	RunsInBackground bool
	// Action is the question's title before the target, such as "Force quit".
	Action string
	// Warning is the question's detail: what the user may lose.
	Warning string
}

var rules = map[Op]Rule{
	OpQuitApp:      {Consent: ConsentNotAsked, RunsInBackground: true, Action: "Quit"},
	OpHideApp:      {Consent: ConsentNotAsked, RunsInBackground: true, Action: "Hide"},
	OpForceQuitApp: {Consent: ConsentAskEveryTime, Action: "Force quit", Warning: "Unsaved changes in it may be lost."},
	OpQuitAllApps:  {Consent: ConsentAskEveryTime, Action: "Quit", Warning: "Each app is asked to close, so unsaved changes may be lost."},
}

// RuleFor returns the rule of op. An op without a rule asks every time and never runs in the background, so an effect
// added without a policy fails closed.
func RuleFor(op Op) Rule {
	if rule, ok := rules[op]; ok {
		return rule
	}
	return Rule{Consent: ConsentAskEveryTime, Action: string(op)}
}
