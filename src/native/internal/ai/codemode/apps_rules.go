package codemode

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/services"
)

// appsAccessor is the accessor chain of the apps service, ctx.Desktop().Apps().
const appsAccessor = "Desktop().Apps"

// appEffectHost is what the gate reads from the program's own apps service before it describes or asks about an app
// effect: the app the index lists at a path, and the force quit question the host's effect policy would ask now.
type appEffectHost interface {
	IndexedAppAt(path string) (api.App, error)
	ForceQuitQuestion(path string) (question services.Question, running bool, err error)
}

// appPlan is the app a call names, as the host index lists it, and for a force quit the policy's question.
type appPlan struct {
	app      api.App
	question *services.Question
}

// appsRules are the app operations a program may use, through the same desktop.apps operations, index checks and
// execution policy an extension's call meets. Reads run unasked. Quit and Hide follow the host policy, which runs them
// without asking. Force quit may lose unsaved work: it asks every time with every process it ends, and runs only when
// the host's own policy question is still the one the user answered. Opening an app stays with the open_app tool,
// which asks; quitting every app, uninstalling and icons stay out of reach.
func appsRules() map[key]rule {
	op := func(name string) key { return key{protocol.ServiceDesktopApps, name} }
	return map[key]rule{
		op(protocol.OpList):      {class: ClassRead, label: "Listing apps", describe: describeNothing, journal: journalNone},
		op(protocol.OpSearch):    {class: ClassRead, label: "Searching apps", describe: describeAppSearch, journal: journalNone},
		op(protocol.OpFrontmost): {class: ClassRead, label: "Reading the app in front", describe: describeNothing, journal: journalNone},
		op(protocol.OpRunning):   {class: ClassRead, label: "Checking which apps run", describe: describeNothing, journal: journalNone},
		op(protocol.OpQuit): {class: ClassWrite, label: "Quitting an app", prepare: prepareAppEffect,
			describe: describeAppEffect("Quit"), journal: journalAppQuit},
		op(protocol.OpHideApp): {class: ClassWrite, label: "Hiding an app", method: "Hide", prepare: prepareAppEffect,
			describe: describeAppEffect("Hide"), journal: journalAppHidden},
		op(protocol.OpForceQuit): {class: ClassDestructive, label: "Force quitting an app", prepare: prepareForceQuit,
			classify: classifyForceQuit, indexClass: string(ClassDestructive), describe: describeForceQuit,
			subject: describeAppEffect("Force quit"), journal: journalAppForceQuit, dispatch: dispatchForceQuit},
	}
}

func describeAppSearch(_ *gate, call protocol.ServiceCall) string {
	var args protocol.QueryArgs
	_ = json.Unmarshal(call.Args, &args)
	return fmt.Sprintf("Apps named like “%s”", clip(args.Query, 60))
}

// prepareAppEffect finds the app the call's path names in the host index, so the row names it from host data. A path
// the index does not list fails here, unasked and unrun, as the service would refuse it.
func prepareAppEffect(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	app, err := g.indexedApp(call)
	if err != nil {
		return call, err
	}
	keepPlan(g, appPlan{app: app})
	return call, nil
}

// prepareForceQuit also reads the question the host's policy asks now, with every live process the force quit ends.
func prepareForceQuit(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	app, err := g.indexedApp(call)
	if err != nil {
		return call, err
	}
	question, running, err := g.apps.ForceQuitQuestion(app.Path)
	if err != nil {
		return call, err
	}
	plan := appPlan{app: app}
	if running {
		plan.question = &question
	}
	keepPlan(g, plan)
	return call, nil
}

// indexedApp is the indexed app the call's path names.
func (g *gate) indexedApp(call protocol.ServiceCall) (api.App, error) {
	if g.apps == nil {
		return api.App{}, fmt.Errorf("apps are not available in this build")
	}
	var args protocol.PathArgs
	if err := json.Unmarshal(call.Args, &args); err != nil {
		return api.App{}, fmt.Errorf("the app path is not readable: %w", err)
	}
	return g.apps.IndexedAppAt(args.Path)
}

// classifyForceQuit asks nothing about an app that is not running: the service then ends nothing, and its
// confirmation, bound to no question, refuses a force quit of an app that started since.
func classifyForceQuit(g *gate) (Class, string) {
	if keptPlan[appPlan](g).question == nil {
		return ClassRead, protocol.ServiceDesktopApps
	}
	return ClassDestructive, protocol.ServiceDesktopApps
}

// describeAppEffect names an effect on the app the host index lists, with where it is installed.
func describeAppEffect(verb string) func(*gate, protocol.ServiceCall) string {
	return func(g *gate, _ protocol.ServiceCall) string {
		app := keptPlan[appPlan](g).app
		if app.Path == "" {
			return verb + " an app"
		}
		return fmt.Sprintf("%s %s (%s)", verb, app.Name, quotedPath(app.Path))
	}
}

// describeForceQuit is the force quit question: the host policy's own words and every process it ends.
func describeForceQuit(g *gate, call protocol.ServiceCall) string {
	plan := keptPlan[appPlan](g)
	if plan.question == nil {
		return describeAppEffect("Force quit")(g, call) + ". It is not running, so nothing ends."
	}
	lines := append([]string{plan.question.Action + ". " + plan.question.Detail}, plan.question.Covers...)
	return strings.Join(lines, "\n")
}

// dispatchForceQuit lets the apps service run the force quit the user allowed. The service asks its policy's question
// again with the processes it finds then, and the gate's confirmation says yes only to the question the user saw: a
// process that started or ended since then fails the call, and an app that was not running is never force quit.
func dispatchForceQuit(g *gate, ctx context.Context, call protocol.ServiceCall) protocol.ServiceReply {
	g.bindConfirmation(keptPlan[appPlan](g).question)
	defer g.unbindConfirmation()
	return g.execute(ctx, key{call.Service, call.Op}, call)
}

// boundConfirmation is the one policy question the call the gate runs may confirm. A nil question confirms none.
type boundConfirmation struct {
	question *services.Question
}

// confirms reports whether the service's question is the one the user answered: the same words, and the same target
// by the host's identity of it, such as each process's ID, program, start time and bundle, which the words do not all
// show. A process that took a freed ID, or restarted with the same program, is another target.
func (b boundConfirmation) confirms(asked services.Question) bool {
	return b.question != nil && b.question.Target != "" && b.question.Target == asked.Target &&
		b.question.Action == asked.Action && b.question.Detail == asked.Detail && slices.Equal(b.question.Covers, asked.Covers)
}

func (g *gate) bindConfirmation(question *services.Question) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.binding = &boundConfirmation{question: question}
}

func (g *gate) unbindConfirmation() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.binding = nil
}

func journalAppQuit(g *gate, _ protocol.ServiceCall, reply protocol.ServiceReply) string {
	name := keptPlan[appPlan](g).app.Name
	var result api.QuitResult
	_ = json.Unmarshal(reply.Data, &result)
	switch {
	case !result.WasRunning:
		return name + " was not running, so nothing quit"
	case result.Quit:
		return "quit " + name
	}
	return "asked " + name + " to quit; it is still running, perhaps to save first"
}

func journalAppHidden(g *gate, _ protocol.ServiceCall, _ protocol.ServiceReply) string {
	return "hid " + keptPlan[appPlan](g).app.Name
}

func journalAppForceQuit(g *gate, _ protocol.ServiceCall, reply protocol.ServiceReply) string {
	name := keptPlan[appPlan](g).app.Name
	var result api.QuitResult
	_ = json.Unmarshal(reply.Data, &result)
	switch {
	case !result.WasRunning:
		return name + " was not running, so nothing was force quit"
	case result.Killed && result.Quit:
		return "force quit " + name + " (the user allowed it)"
	case result.Killed:
		return "force quit some of " + name + "'s processes (the user allowed it); the others had already ended or changed, so they were left alone"
	}
	return "force quit nothing: " + name + "'s processes had already ended or changed, so they were left alone"
}
