package codemode

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// classOfThePaletteItem is the class the index shows for an open: the host classes it from the item it opens.
const classOfThePaletteItem = "write for a page Nevermind lists as navigation only, else external, asking each time"

// paletteHandleKind names the palette items among the turn's handles; every palette ref the model reads starts with it.
const paletteHandleKind = "palette-item"

// paletteSearchPlan is the query of a search call.
type paletteSearchPlan struct {
	query string
}

// paletteOpenPlan is the open the host prepared and the user is asked about, and the prompt it fills the composer with.
type paletteOpenPlan struct {
	opening PaletteOpening
	prompt  string
}

// paletteRules are the operations of the palette, which the gate serves itself: extensions have no palette service. A
// search reads public metadata from the catalog. An open asks every time: Write for a page the host lists as navigation
// only, External for everything else. Once the turn read private data, an open that runs an extension's code is refused.
func paletteRules() map[key]rule {
	op := func(name string) key { return key{protocol.ServicePalette, name} }
	open := rule{class: ClassExternal, label: "Opening a palette item", prepare: preparePaletteOpen, classify: classifyPaletteOpen,
		indexClass: classOfThePaletteItem, describe: describePaletteOpen, subject: paletteOpenSubject, journal: journalPaletteOpened,
		startsExtensionCode: opensAnExtensionCommand, asksEveryTime: true, scopeIgnoresArguments: true, dispatch: dispatchPaletteOpen}
	withPrompt := open
	withPrompt.disclosesInPrivateTurn = true
	return map[key]rule{
		op(protocol.OpSearch): {class: ClassRead, label: "Searching the palette", prepare: preparePaletteSearch,
			describe: describePaletteSearch, journal: journalPaletteSearch, dispatch: dispatchPaletteSearch},
		op(protocol.OpOpen):           open,
		op(protocol.OpOpenWithPrompt): withPrompt,
	}
}

var (
	errPaletteUnavailable = errors.New("the palette is not available in this build")
	errPaletteRefUnknown  = errors.New("this ref is not one Palette().Search returned in this chat turn; search again")
)

func preparePaletteSearch(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.QueryArgs
	_ = json.Unmarshal(call.Args, &args)
	keepPlan(g, paletteSearchPlan{query: args.Query})
	return call, nil
}

// dispatchPaletteSearch runs the search and gives the model a handle of this turn for each item, standing for the target
// the host found, so a ref the model forges, keeps from another turn or reads from another chat opens nothing.
func dispatchPaletteSearch(g *gate, ctx context.Context, _ protocol.ServiceCall) protocol.ServiceReply {
	if g.palette == nil {
		return failure(api.CodeUnavailable, errPaletteUnavailable.Error())
	}
	hits := g.palette.Search(ctx, keptPlan[paletteSearchPlan](g).query)
	items := make([]api.PaletteItem, 0, len(hits))
	for _, hit := range hits {
		item := hit.Item
		item.Ref = issuePaletteHandle(g.handles, hit.Target)
		items = append(items, item)
	}
	data, _ := json.Marshal(items)
	return protocol.ServiceReply{Data: data}
}

// issuePaletteHandle is the turn's handle of a target: its identity, with its operation and revision as the version, so
// a changed item gets another handle.
func issuePaletteHandle(handles *agent.Handles, target PaletteTarget) string {
	version, _ := json.Marshal([]string{target.Operation, target.Revision})
	return handles.Issue(paletteHandleKind, target.Identity, string(version))
}

// resolvePaletteHandle is the target a palette handle of this turn stands for.
func resolvePaletteHandle(handles *agent.Handles, handle string) (PaletteTarget, bool) {
	identity, version, issued := handles.Resolve(paletteHandleKind, handle)
	var bound []string
	if !issued || json.Unmarshal([]byte(version), &bound) != nil || len(bound) != 2 {
		return PaletteTarget{}, false
	}
	return PaletteTarget{Identity: identity, Operation: bound[0], Revision: bound[1]}, true
}

// preparePaletteOpen resolves the turn's handle to its target and has the host prepare the open: the host finds the
// item again, refuses it when its operation or revision changed since the search, and binds the page the question shows
// on. Nothing opens before the user allows it.
func preparePaletteOpen(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.PaletteOpenArgs
	_ = json.Unmarshal(call.Args, &args)
	plan := paletteOpenPlan{opening: PaletteOpening{Item: api.PaletteItem{Title: clip(args.Ref, 40)}}, prompt: args.Prompt}
	defer func() { keepPlan(g, plan) }()
	if g.palette == nil {
		return call, errPaletteUnavailable
	}
	target, found := resolvePaletteHandle(g.handles, args.Ref)
	if !found {
		return call, errPaletteRefUnknown
	}
	opening, err := g.palette.Prepare(g.runCtx, target)
	if err != nil {
		return call, err
	}
	plan.opening = opening
	if call.Op == protocol.OpOpenWithPrompt && !opening.Item.TakesPrompt {
		return call, fmt.Errorf("“%s” takes no prompt; use Open", opening.Item.Title)
	}
	return call, nil
}

// dispatchPaletteOpen runs the open the user allowed, on the page they allowed it from.
func dispatchPaletteOpen(g *gate, ctx context.Context, _ protocol.ServiceCall) protocol.ServiceReply {
	plan := keptPlan[paletteOpenPlan](g)
	if err := g.palette.Open(ctx, plan.opening, plan.prompt); err != nil {
		failure := api.FailureOf(err)
		return protocol.ServiceReply{Failure: &failure}
	}
	return protocol.ServiceReply{}
}

// classifyPaletteOpen is the class of what the item does, and the scope of an answer: the item's stable target and
// effect, and the prompt, so a decline holds for the same item through a new search and a new ref.
func classifyPaletteOpen(g *gate) (Class, string) {
	plan := keptPlan[paletteOpenPlan](g)
	class := ClassExternal
	if plan.opening.NavigationOnly {
		class = ClassWrite
	}
	target := plan.opening.Target
	return class, fmt.Sprintf("%s|%s|%s|%s|%s|%s", protocol.ServicePalette, target.Identity, target.Operation, target.Revision,
		class, promptFingerprint(plan.prompt))
}

// promptFingerprint names a prompt in an answer's scope without keeping its words there. It names the prompt as the
// composer sends it, trimmed, so a blank prompt is the same question as an Open.
func promptFingerprint(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}

func opensAnExtensionCommand(g *gate) bool {
	return keptPlan[paletteOpenPlan](g).opening.RunsExtensionCode
}

func describePaletteSearch(g *gate, _ protocol.ServiceCall) string {
	query := keptPlan[paletteSearchPlan](g).query
	if query == "" {
		return "What the palette lists first"
	}
	return fmt.Sprintf("Palette items matching “%s”", clip(query, 60))
}

func journalPaletteSearch(_ *gate, _ protocol.ServiceCall, reply protocol.ServiceReply) string {
	var items []api.PaletteItem
	_ = json.Unmarshal(reply.Data, &items)
	return fmt.Sprintf("found %d palette %s; their refs work only in this chat turn", len(items), plural(len(items), "item", "items"))
}

// describePaletteOpen is the question of an open, which the host writes from the catalog: the item, where it comes from
// and what selecting it does, with every hidden character written out.
func describePaletteOpen(g *gate, _ protocol.ServiceCall) string {
	plan := keptPlan[paletteOpenPlan](g)
	question := paletteOpenEffect(plan.opening)
	if plan.prompt != "" {
		question += fmt.Sprintf(" Its message box starts with “%s”; you still send it.", clip(plan.prompt, 400))
	}
	return agent.VisiblePayload(question)
}

// paletteOpenEffect says what selecting the item does, in the user's words: a page for an item the host lists as
// navigation only, and otherwise the consequence the host knows, or that it may change things outside the chat.
func paletteOpenEffect(opening PaletteOpening) string {
	item := opening.Item
	where := paletteItemOrigin(item)
	switch {
	case opening.NavigationOnly:
		return fmt.Sprintf("Open “%s” (%s) in the palette. It shows that page; nothing else runs.", item.Title, where)
	case opening.Effect != "":
		return fmt.Sprintf("Select “%s” (%s) in the palette. %s %s.", item.Title, where, item.Title, opening.Effect)
	case opening.RunsExtensionCode:
		return fmt.Sprintf("Run “%s”, a command of the extension “%s”. It runs that extension's code, which can change "+
			"things outside this chat.", item.Title, item.Extension)
	}
	return fmt.Sprintf("Select “%s” (%s) in the palette. It runs that Nevermind action, which can change things outside "+
		"this chat.", item.Title, where)
}

// paletteItemOrigin names where an item comes from: its extension, or Nevermind.
func paletteItemOrigin(item api.PaletteItem) string {
	if item.Extension != "" {
		return item.Extension
	}
	return "Nevermind"
}

// paletteOpenSubject names an open for the model by the item only. A prompt can hold private data, so it stays in the
// user's question.
func paletteOpenSubject(g *gate, _ protocol.ServiceCall) string {
	item := keptPlan[paletteOpenPlan](g).opening.Item
	return fmt.Sprintf("Open “%s” (%s)", item.Title, paletteItemOrigin(item))
}

func journalPaletteOpened(g *gate, _ protocol.ServiceCall, _ protocol.ServiceReply) string {
	plan := keptPlan[paletteOpenPlan](g)
	line := fmt.Sprintf("opened “%s” in the palette as the user would select it (the user allowed it)", plan.opening.Item.Title)
	if plan.prompt != "" {
		line += "; the prompt waits in the composer until the user sends it"
	}
	return line
}
