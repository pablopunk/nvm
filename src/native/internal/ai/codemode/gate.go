package codemode

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/features/notes"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Defaults of a run's bounds.
const (
	DefaultMaxServiceCalls = 50
	// DefaultApprovalWait is how long a question waits for the user, the palette's own wait for a destructive call.
	DefaultApprovalWait = services.ConfirmWait
)

// serviceHandler answers service calls: the extension services of the program's synthetic identity.
type serviceHandler interface {
	Serve(ctx context.Context, call protocol.ServiceCall) protocol.ServiceReply
}

// gate is the host side of one run's service calls and the security boundary of code mode. It decides, for each call,
// whether it is on the table, how many calls the run has made, whether the user must allow it, and only then lets the
// extension services answer. The extension services stay a second line: they refuse a delete the gate did not allow.
type gate struct {
	rules       map[key]rule
	notes       func() *notes.Store
	preferences services.PreferenceEditor
	shortcuts   services.ShortcutEditor
	aliases     services.AliasEditor
	jobs        services.JobsSurface
	extensions  services.ExtensionsEditor
	tools       services.AIToolHost
	history     func() *clipboard.History
	palette     PaletteHost
	files       *fileHost
	// apps is the program's own apps service, read to name an app and to prepare a force quit's question.
	apps         appEffectHost
	clock        platform.Clock
	runCtx       context.Context
	steps        agent.SubCalls
	maxCalls     int
	approvalWait time.Duration
	// handles are the turn's opaque names of the clipboard items and palette items its programs found.
	handles *agent.Handles

	mu      sync.Mutex
	inner   serviceHandler
	count   int
	allowed *key
	// binding, while set, limits the confirmation of the allowed call to the one policy question the user answered.
	binding *boundConfirmation
	// answers are the user's answers this turn, by answerScope: a decline of any class and an allow of a sensitive read.
	// The turn owns them, so they outlive this run.
	answers *agent.Answers
	entries []entry
	// titles are the note titles the gate read from the store to describe a call, kept so the journal can name a note
	// the call then removed.
	titles map[string]string
	// plan is what the rule's prepare step learned from the host for the call being asked about or run; see keepPlan.
	plan any
	// privateData is the turn's record of private data read, which every run of the turn shares.
	privateData *agent.PrivateData
	// readPrivateData is set once a call of this run read private data, so the run's result is private.
	readPrivateData bool
}

type gateConfig struct {
	rules        map[key]rule
	notes        func() *notes.Store
	preferences  services.PreferenceEditor
	shortcuts    services.ShortcutEditor
	aliases      services.AliasEditor
	jobs         services.JobsSurface
	extensions   services.ExtensionsEditor
	tools        services.AIToolHost
	history      func() *clipboard.History
	palette      PaletteHost
	files        *fileHost
	clock        platform.Clock
	runCtx       context.Context
	steps        agent.SubCalls
	answers      *agent.Answers
	handles      *agent.Handles
	privateData  *agent.PrivateData
	maxCalls     int
	approvalWait time.Duration
}

func newGate(cfg gateConfig) *gate {
	if cfg.maxCalls <= 0 {
		cfg.maxCalls = DefaultMaxServiceCalls
	}
	if cfg.approvalWait <= 0 {
		cfg.approvalWait = DefaultApprovalWait
	}
	if cfg.answers == nil {
		cfg.answers = &agent.Answers{}
	}
	if cfg.privateData == nil {
		cfg.privateData = &agent.PrivateData{}
	}
	if cfg.handles == nil {
		cfg.handles = &agent.Handles{}
	}
	return &gate{rules: cfg.rules, notes: cfg.notes, shortcuts: cfg.shortcuts, aliases: cfg.aliases, jobs: cfg.jobs, extensions: cfg.extensions, clock: cfg.clock, runCtx: cfg.runCtx, steps: cfg.steps,
		maxCalls: cfg.maxCalls, approvalWait: cfg.approvalWait, answers: cfg.answers, titles: map[string]string{}, preferences: cfg.preferences, tools: cfg.tools,
		privateData: cfg.privateData, history: cfg.history, palette: cfg.palette, handles: cfg.handles, files: cfg.files}
}

// Serve is the supervisor's service handler for the program.
func (g *gate) Serve(ctx context.Context, call protocol.ServiceCall) protocol.ServiceReply {
	k := key{call.Service, call.Op}
	over := g.countCall()
	r, listed := g.rules[k]
	if !listed {
		return g.refuseUnlisted(call)
	}
	if over {
		return g.refuseOverLimit(r, call)
	}
	g.forgetPlan()
	call, unprepared := r.prepared(g, call)
	r, scope := r.classified(g, k)
	disclosure := g.disclosesPrivateData(r)
	step := g.begin(r.label, disclosureLabelled(r.describe(g, call), disclosure))
	if unprepared != nil {
		failure := api.Failure{Code: api.CodeInvalid, Message: unprepared.Error()}
		return g.finishFailed(r, call, step, failure, failure)
	}
	if g.startsExtensionCodeAfterPrivateRead(r) {
		return g.refuseAfterPrivateRead(r, call, step)
	}
	if verdict := g.verdict(r, r.answerScope(k, scope, call), step, disclosure); verdict != outcomeRan {
		return g.finishWithoutRunning(r, call, step, verdict)
	}
	reply := g.run(ctx, r, k, call)
	g.noteWhatTheCallRead(r)
	if reply.Failure != nil {
		return g.finishFailed(r, call, step, *reply.Failure, r.modelFailureOfRun(*reply.Failure))
	}
	return g.finishRan(r, call, step, reply)
}

// verdict decides whether the call may run: the run must still be live, and a class that asks needs the user's allow,
// as does a disclosure, every time. An answer covers only the exact operation and resource of scope: a decline is final
// for the run, and the allow of a sensitive read covers its exact repeats.
func (g *gate) verdict(r rule, scope string, step agent.SubCall, disclosure bool) outcome {
	if g.runCtx.Err() != nil {
		return outcomeCancelled
	}
	if disclosure {
		return g.askDisclosure(r, scope, step)
	}
	if !r.asks() {
		return outcomeRan
	}
	if allowed, answered := g.earlierAnswer(scope); answered {
		if !allowed {
			return outcomeDeclinedEarlier
		}
		return outcomeRan
	}
	answer := g.ask(step)
	g.keepAnswer(r.class, scope, answer)
	return answer
}

// askDisclosure asks about a call that may disclose the turn's private data. Every call asks, as an earlier allow
// covered a turn that had not read it yet, but a decline holds: the same question is not put again after a no.
func (g *gate) askDisclosure(r rule, scope string, step agent.SubCall) outcome {
	if allowed, answered := g.earlierAnswer(scope); answered && !allowed {
		return outcomeDeclinedEarlier
	}
	answer := g.ask(step)
	if answer == outcomeDeclined {
		g.keepAnswer(r.class, scope, answer)
	}
	return answer
}

// ask puts the call's question to the user and waits. A chat that cannot ask refuses: a destructive or external call
// never runs without an answer.
func (g *gate) ask(step agent.SubCall) outcome {
	if g.steps == nil {
		return outcomeRefused
	}
	waitCtx, cancel := context.WithTimeout(g.runCtx, g.approvalWait)
	defer cancel()
	allowed, err := step.Ask(waitCtx)
	switch {
	case g.runCtx.Err() != nil:
		return outcomeCancelled
	case err != nil:
		return outcomeUnanswered
	case !allowed:
		return outcomeDeclined
	}
	return outcomeRan
}

// run runs one call the gate allowed: the rule's own dispatch of the host's plan, or the extension services.
func (g *gate) run(ctx context.Context, r rule, k key, call protocol.ServiceCall) protocol.ServiceReply {
	if r.dispatch == nil {
		return g.execute(ctx, k, call)
	}
	if ctx.Err() != nil || g.runCtx.Err() != nil {
		return failure(api.CodeCancelled, "the chat was stopped before this call ran")
	}
	return r.dispatch(g, ctx, call)
}

// execute lets the extension services answer one call the gate allowed. The allowance is for exactly this call and is
// taken back when it returns, so a bug above fails closed at the service's own confirmation.
func (g *gate) execute(ctx context.Context, k key, call protocol.ServiceCall) protocol.ServiceReply {
	g.mu.Lock()
	g.allowed = &k
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.allowed = nil
		g.mu.Unlock()
	}()
	if ctx.Err() != nil || g.runCtx.Err() != nil {
		return failure(api.CodeCancelled, "the chat was stopped before this call ran")
	}
	return g.inner.Serve(ctx, call)
}

// confirm is the confirmation port of the program's extension services. It says yes only while the gate has allowed a
// call and only once for it, so the service's own question can never be answered by anything but the gate. A call
// bound to the question the user answered, such as a force quit, is confirmed only for that same question.
func (g *gate) confirm(_ context.Context, question services.Question) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.allowed == nil {
		return false, nil
	}
	g.allowed = nil
	if g.binding != nil && !g.binding.confirms(question) {
		return false, nil
	}
	return true, nil
}

// countCall counts a call of the run, listed or not, and reports whether the run is past its limit.
func (g *gate) countCall() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.count++
	return g.count > g.maxCalls
}

// begin starts the nested row of a call. Without a chat to show it, the row is silent.
func (g *gate) begin(label, detail string) agent.SubCall {
	if g.steps == nil {
		return silentStep{}
	}
	return g.steps.Begin(label, detail)
}

func (g *gate) record(e entry) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.entries = append(g.entries, e)
}

// journal returns what the gate recorded, in call order.
func (g *gate) journal() []entry {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]entry(nil), g.entries...)
}

// refuseUnlisted answers a call to an operation with no rule. The program is told which operation, and the user sees a row.
func (g *gate) refuseUnlisted(call protocol.ServiceCall) protocol.ServiceReply {
	name := call.Service + "." + call.Op
	g.begin("Blocked a call", name).End(agent.CallRefused, "Not allowed for programs", name+" is not available to programs")
	g.record(entry{class: ClassRead, outcome: outcomeRefused, line: fmt.Sprintf("refused %s: programs cannot use it", name)})
	return failure(api.CodePermission, fmt.Sprintf("%s is not available to programs", name))
}

func (g *gate) refuseOverLimit(r rule, call protocol.ServiceCall) protocol.ServiceReply {
	message := fmt.Sprintf("a program may make at most %d Nevermind calls; combine them or read less", g.maxCalls)
	g.begin(r.label, "").End(agent.CallRefused, "Too many calls", message)
	g.record(entry{class: r.class, outcome: outcomeRefused, line: fmt.Sprintf("refused %s.%s: %s", call.Service, call.Op, message)})
	return failure(api.CodeQuota, message)
}

// finishWithoutRunning closes the row of a call that did not run and tells the program why.
func (g *gate) finishWithoutRunning(r rule, call protocol.ServiceCall, step agent.SubCall, why outcome) protocol.ServiceReply {
	what := r.journalSubject(g, call)
	var e entry
	var reply protocol.ServiceReply
	switch why {
	case outcomeDeclined:
		step.End(agent.CallRefused, "Refused by you", "The user did not allow this.")
		e = entry{r.class, why, fmt.Sprintf("%s: the user declined, so it was not done", lowerFirst(what))}
		reply = failure(api.CodePermission, "the user declined this action, so it was not done; do not try it again")
	case outcomeDeclinedEarlier:
		step.End(agent.CallRefused, "Refused by you earlier", "The user already declined this exact action in this chat.")
		e = entry{r.class, why, fmt.Sprintf("%s: the user declined it earlier in this chat, so it was not asked again or done", lowerFirst(what))}
		reply = failure(api.CodePermission, "the user already declined this exact action in this chat, so it was not asked again and was not done; do not try it again")
	case outcomeUnanswered:
		step.End(agent.CallRefused, "No answer in time", "The user did not answer in time.")
		e = entry{r.class, why, fmt.Sprintf("%s: the user did not answer in time, so it was not done", lowerFirst(what))}
		reply = failure(api.CodePermission, "the user did not answer in time, so it was not done")
	case outcomeRefused:
		step.End(agent.CallRefused, "Needs your answer", "This chat cannot ask you, so it was not run.")
		e = entry{r.class, why, fmt.Sprintf("%s: this chat cannot ask the user, so it was not done", lowerFirst(what))}
		reply = failure(api.CodePermission, "this action needs the user's approval and this chat cannot ask for it")
	default:
		step.End(agent.CallCancelled, "Stopped before it ran", "The chat was stopped.")
		e = entry{r.class, why, fmt.Sprintf("%s: the chat was stopped before it ran", lowerFirst(what))}
		reply = failure(api.CodeCancelled, "the chat was stopped")
	}
	g.record(e)
	return reply
}

// finishFailed closes the row of a call that failed. The user's row shows failure as it came; the model's journal and the
// program read toldModel, which differs when the failure's words are an extension's.
func (g *gate) finishFailed(r rule, call protocol.ServiceCall, step agent.SubCall, failure, toldModel api.Failure) protocol.ServiceReply {
	subject := lowerFirst(r.journalSubject(g, call))
	step.End(agent.CallFailed, "Failed: "+failure.Message, fmt.Sprintf("%s failed: %s", subject, failure.Message))
	g.record(entry{r.class, outcomeFailed, fmt.Sprintf("%s failed: %s", subject, toldModel.Message)})
	return protocol.ServiceReply{Failure: &toldModel}
}

// finishRan closes the row of a call the services answered.
func (g *gate) finishRan(r rule, call protocol.ServiceCall, step agent.SubCall, reply protocol.ServiceReply) protocol.ServiceReply {
	line := r.journal(g, call, reply)
	if line == "" {
		line = lowerFirst(r.label)
	}
	step.End(agent.CallRan, clip(line, 120), line)
	g.record(entry{r.class, outcomeRan, line})
	return reply
}

// failure is a refused or failed reply.
func failure(code api.ErrorCode, message string) protocol.ServiceReply {
	return protocol.ServiceReply{Failure: &api.Failure{Code: code, Message: message}}
}

func lowerFirst(text string) string {
	if text == "" {
		return text
	}
	runes := []rune(text)
	if runes[0] >= 'A' && runes[0] <= 'Z' {
		runes[0] += 'a' - 'A'
	}
	return string(runes)
}

// silentStep is the nested call of a run that has no chat to show it.
type silentStep struct{}

func (silentStep) Ask(context.Context) (bool, error)    { return false, nil }
func (silentStep) End(agent.CallStatus, string, string) {}

// remember keeps the title the gate read for a note id.
func (g *gate) remember(id, title string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.titles[id] = title
}

// remembered returns the title the gate read for a note id, or "" when it read none.
func (g *gate) remembered(id string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.titles[id]
}
