package codemode

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// fakeTarget is one item of the fake catalog and how the host classes it.
type fakeTarget struct {
	item           api.PaletteItem
	target         PaletteTarget
	navigationOnly bool
	effect         string
	runsExtension  bool
}

// fakePalette is the host's palette catalog: a Nevermind page, a host action, a built-in command with a known effect,
// an extension's command and the builder's new extension entry. It records every search and open; it cannot render a
// page or run an action. dismissed stands for a palette the user dismissed after allowing an open.
type fakePalette struct {
	mu        sync.Mutex
	targets   []fakeTarget
	searches  []string
	opened    []string
	dismissed bool
}

func newFakePalette() *fakePalette {
	target := func(identity string) PaletteTarget {
		return PaletteTarget{Identity: identity, Operation: identity + "-op"}
	}
	return &fakePalette{targets: []fakeTarget{
		{item: api.PaletteItem{Title: "Clipboard History", Kind: api.PaletteExtensionCommand, Extension: "Clipboard"},
			target: target("host-clipboard"), navigationOnly: true},
		{item: api.PaletteItem{Title: "Check for Updates", Kind: api.PaletteCommand}, target: target("host-updates")},
		{item: api.PaletteItem{Title: "Cancel Timer", Kind: api.PaletteExtensionCommand, Extension: "Timers"},
			target: target("host-cancel-timer"), effect: "cancels the running timer"},
		{item: api.PaletteItem{Title: "Weather Forecast", Kind: api.PaletteExtensionCommand, Extension: "Weather"},
			target: PaletteTarget{Identity: "host-weather", Operation: "host-weather-op", Revision: "r1"}, runsExtension: true},
		{item: api.PaletteItem{Title: "Create Extension with AI", Kind: api.PaletteNewExtension, TakesPrompt: true},
			target: target("host-builder"), effect: "starts a new AI builder chat"},
	}}
}

func (f *fakePalette) Search(_ context.Context, query string) []PaletteHit {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searches = append(f.searches, query)
	var hits []PaletteHit
	for _, one := range f.targets {
		if strings.Contains(strings.ToLower(one.item.Title), strings.ToLower(query)) {
			hits = append(hits, PaletteHit{Item: one.item, Target: one.target})
		}
	}
	return hits
}

func (f *fakePalette) Prepare(_ context.Context, target PaletteTarget) (PaletteOpening, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	one, err := f.unchangedLocked(target)
	if err != nil {
		return PaletteOpening{}, err
	}
	return PaletteOpening{Item: one.item, Target: one.target, NavigationOnly: one.navigationOnly, Effect: one.effect,
		RunsExtensionCode: one.runsExtension, Presentation: "the chat page"}, nil
}

func (f *fakePalette) Open(_ context.Context, opening PaletteOpening, prompt string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dismissed || opening.Presentation != "the chat page" {
		return fmt.Errorf("the palette left the page this was allowed on; ask again: %w", api.ErrInvalidInput)
	}
	if _, err := f.unchangedLocked(opening.Target); err != nil {
		return err
	}
	f.opened = append(f.opened, opening.Target.Identity+"|"+prompt)
	return nil
}

func (f *fakePalette) unchangedLocked(target PaletteTarget) (fakeTarget, error) {
	for _, one := range f.targets {
		if one.target == target {
			return one, nil
		}
	}
	return fakeTarget{}, fmt.Errorf("this palette item changed since the search; search again: %w", api.ErrInvalidInput)
}

// change gives an item a new operation, as an extension that changed what its command runs does.
func (f *fakePalette) change(identity, operation string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.targets {
		if f.targets[i].target.Identity == identity {
			f.targets[i].target.Operation = operation
		}
	}
}

// forget removes an item from the palette, as an extension that was turned off leaves it.
func (f *fakePalette) forget(identity string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.targets = slices.DeleteFunc(f.targets, func(one fakeTarget) bool { return one.target.Identity == identity })
}

func (f *fakePalette) dismiss() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dismissed = true
}

func (f *fakePalette) openedRefs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.opened...)
}

func paletteFixture(t *testing.T) (*fixture, *fakePalette) {
	palette := newFakePalette()
	return newFixture(t, func(opts *Options) { opts.Palette = palette }), palette
}

// openFirst is a program that opens the first item a search finds, with prompt when it is not empty.
func openFirst(query, prompt string) string {
	open := `ctx.Palette().Open(items[0].Ref)`
	if prompt != "" {
		open = fmt.Sprintf(`ctx.Palette().OpenWithPrompt(items[0].Ref, %q)`, prompt)
	}
	return fmt.Sprintf(`items := ctx.Palette().Search(%q)
if len(items) == 0 { return "none", nil }
return items[0].Title, %s`, query, open)
}

func askedRows(f *fixture) []fakeRow {
	var asked []fakeRow
	for _, row := range f.steps.snapshot() {
		if row.asked {
			asked = append(asked, row)
		}
	}
	return asked
}

// searchedRef is the ref the model reads for the first item a search finds in the turn of ctx.
func searchedRef(t *testing.T, f *fixture, ctx context.Context, query string) string {
	t.Helper()
	result := f.runIn(ctx, fmt.Sprintf(`return ctx.Palette().Search(%q)[0].Ref, nil`, query))
	value, _, _ := strings.Cut(strings.TrimPrefix(result.Text, "Result: "), "\n")
	var ref string
	if err := json.Unmarshal([]byte(value), &ref); err != nil || !strings.HasPrefix(ref, paletteHandleKind) {
		t.Fatalf("result = %+v", result)
	}
	return ref
}

// A search reads the catalog's public metadata only: the model reads the items with handles of this turn, never the
// host's targets, and nothing opens or asks.
func TestPaletteSearchGivesTurnRefsAndOpensNothing(t *testing.T) {
	f, palette := paletteFixture(t)
	result := f.run(`return ctx.Palette().Search("clipboard"), nil`)
	if result.Failed {
		t.Fatalf("result = %+v", result)
	}
	contains(t, result.Text, "Clipboard History", `"kind":"extension-command"`, `"extension":"Clipboard"`, `"ref":"`+paletteHandleKind)
	for _, private := range []string{"host-clipboard", "-op", "subtitle", "opens"} {
		if strings.Contains(result.Text, private) {
			t.Fatalf("the model read %q: %s", private, result.Text)
		}
	}
	if len(palette.openedRefs()) != 0 || len(askedRows(f)) != 0 {
		t.Fatalf("a search opened %v or asked %+v", palette.openedRefs(), askedRows(f))
	}
}

// Every open asks, with the question the host writes from the catalog, and selects the item once the user allows it.
func TestPaletteOpenAsksWithTheHostsQuestionAndOpensTheItem(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = allow
	result := f.run(openFirst("clipboard history", ""))
	if result.Failed {
		t.Fatalf("result = %+v", result)
	}
	asked := askedRows(f)
	if len(asked) != 1 {
		t.Fatalf("asked %+v; want one question", asked)
	}
	contains(t, asked[0].detail, "Open “Clipboard History” (Clipboard) in the palette", "nothing else runs")
	contains(t, result.Text, "opened “Clipboard History” in the palette", "the user allowed it")
	if got := palette.openedRefs(); !slices.Equal(got, []string{"host-clipboard|"}) {
		t.Fatalf("opened %v; want the clipboard history", got)
	}
}

func TestPaletteOpenTheUserDeclinesOpensNothing(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = decline
	result := f.run(openFirst("check for updates", ""))
	contains(t, result.Text, "the user declined")
	if len(palette.openedRefs()) != 0 {
		t.Fatalf("a declined open ran: %v", palette.openedRefs())
	}
}

// A decline holds for the same item and effect through a new ref: a program of the turn that reaches the item through
// handles of its own is not asked again.
func TestPaletteDeclineSurvivesANewRef(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = decline
	answers := &agent.Answers{}
	refs := map[string]bool{}
	for range 2 {
		turn := agent.WithAnswers(agent.WithHandles(context.Background(), &agent.Handles{}), answers)
		ref := searchedRef(t, f, turn, "cancel timer")
		refs[ref] = true
		f.runIn(turn, fmt.Sprintf(`return nil, ctx.Palette().Open(%q)`, ref))
	}
	if len(refs) != 2 {
		t.Fatalf("refs %v; want two different refs", refs)
	}
	if asked := askedRows(f); len(asked) != 1 || len(palette.openedRefs()) != 0 {
		t.Fatalf("asked %+v and opened %v; want one question and nothing opened", asked, palette.openedRefs())
	}
}

// A ref the model made up, a host identity it guessed, and a ref of another turn open nothing and ask nothing. A ref of
// an item that left the palette is refused by the host before anyone is asked.
func TestPaletteRefsForgedGuessedStaleOrFromAnotherTurnAreRefused(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = allow
	for _, forged := range []string{paletteHandleKind + "00112233445566778899aabb", "host-clipboard", ""} {
		result := f.run(fmt.Sprintf(`return nil, ctx.Palette().Open(%q)`, forged))
		contains(t, result.Text, errPaletteRefUnknown.Error())
	}

	turnA, turnB := &agent.Handles{}, &agent.Handles{}
	ref := searchedRef(t, f, agent.WithHandles(context.Background(), turnA), "weather")
	other := f.runIn(agent.WithHandles(context.Background(), turnB), fmt.Sprintf(`return nil, ctx.Palette().Open(%q)`, ref))
	contains(t, other.Text, errPaletteRefUnknown.Error())

	palette.forget("host-weather")
	stale := f.runIn(agent.WithHandles(context.Background(), turnA), fmt.Sprintf(`return nil, ctx.Palette().Open(%q)`, ref))
	contains(t, stale.Text, "changed since the search")
	if len(palette.openedRefs()) != 0 || len(askedRows(f)) != 0 {
		t.Fatalf("a refused ref opened %v or asked %+v", palette.openedRefs(), askedRows(f))
	}
}

// An item whose operation changed between the search and the open is refused before anyone is asked.
func TestPaletteOpenRefusesAnItemWhoseOperationChanged(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = allow
	turn := agent.WithHandles(context.Background(), &agent.Handles{})
	ref := searchedRef(t, f, turn, "cancel timer")
	palette.change("host-cancel-timer", "deletes every timer")
	result := f.runIn(turn, fmt.Sprintf(`return nil, ctx.Palette().Open(%q)`, ref))
	contains(t, result.Text, "changed since the search")
	if len(palette.openedRefs()) != 0 || len(askedRows(f)) != 0 {
		t.Fatalf("a changed item opened %v or asked %+v", palette.openedRefs(), askedRows(f))
	}
}

// The user allowed the open, then dismissed the palette: the open is refused, and nothing reopens it.
func TestPaletteOpenAfterTheUserDismissedThePaletteIsRefused(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = func(*fakeRow, context.Context) (bool, error) {
		palette.dismiss()
		return true, nil
	}
	result := f.run(openFirst("clipboard history", ""))
	contains(t, result.Text, "left the page this was allowed on")
	if len(palette.openedRefs()) != 0 {
		t.Fatalf("a dismissed palette opened %v", palette.openedRefs())
	}
}

// Only an item the host lists as navigation only is a Write; everything else is External, and the question names the
// effect the host knows. Every open asks, and only an extension's command starts extension code.
func TestPaletteOpenClassFollowsTheHostsAllowlist(t *testing.T) {
	cases := map[string]struct {
		class         Class
		startsExtCode bool
		question      string
	}{
		"host-clipboard":    {ClassWrite, false, "It shows that page; nothing else runs."},
		"host-updates":      {ClassExternal, false, "It runs that Nevermind action, which can change things outside this chat."},
		"host-cancel-timer": {ClassExternal, false, "Select “Cancel Timer” (Timers) in the palette. Cancel Timer cancels the running timer."},
		"host-weather":      {ClassExternal, true, "It runs that extension's code"},
		"host-builder":      {ClassExternal, false, "Create Extension with AI starts a new AI builder chat."},
	}
	for identity, want := range cases {
		palette := newFakePalette()
		g := newGate(gateConfig{rules: programRules(), palette: palette, runCtx: context.Background()})
		k := key{protocol.ServicePalette, protocol.OpOpen}
		var target PaletteTarget
		for _, one := range palette.targets {
			if one.target.Identity == identity {
				target = one.target
			}
		}
		args, _ := json.Marshal(protocol.PaletteOpenArgs{Ref: issuePaletteHandle(g.handles, target)})
		r := g.rules[k]
		call, err := r.prepared(g, protocol.ServiceCall{Service: k.service, Op: k.op, Args: args})
		if err != nil {
			t.Fatalf("%s: %v", identity, err)
		}
		classified, _ := r.classified(g, k)
		if classified.class != want.class || !classified.asks() || r.startsExtensionCode(g) != want.startsExtCode {
			t.Errorf("%s: class %s, asks %v, starts extension code %v; want %+v", identity, classified.class, classified.asks(), r.startsExtensionCode(g), want)
		}
		if question := r.describe(g, call); !strings.Contains(question, want.question) {
			t.Errorf("%s: question %q; want it to say %q", identity, question, want.question)
		}
	}
}

// Once the turn read private data, an open that runs an extension's code is refused unasked; a page of Nevermind still
// opens, after the user allows it.
func TestPrivateTurnRefusesAnExtensionCommandButOpensANevermindPage(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = allow
	private := &agent.PrivateData{}
	private.MarkRead()
	ctx := agent.WithPrivateData(context.Background(), private)
	refused := f.runIn(ctx, openFirst("weather", ""))
	contains(t, refused.Text, privateTurnRefusal)
	if len(askedRows(f)) != 0 {
		t.Fatalf("a refused open asked: %+v", askedRows(f))
	}
	opened := f.runIn(ctx, openFirst("clipboard history", ""))
	if opened.Failed {
		t.Fatalf("result = %+v", opened)
	}
	if got := palette.openedRefs(); !slices.Equal(got, []string{"host-clipboard|"}) {
		t.Fatalf("opened %v; want only the clipboard history", got)
	}
}

// OpenWithPrompt opens the builder's new extension entry with the prompt in its composer, which the question shows and
// the user still sends. An item that takes no prompt refuses one before anyone is asked.
func TestOpenWithPromptFillsTheBuilderComposer(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = allow
	result := f.run(openFirst("create extension", "a pomodoro timer"))
	if result.Failed {
		t.Fatalf("result = %+v", result)
	}
	asked := askedRows(f)
	if len(asked) != 1 {
		t.Fatalf("asked %+v; want one question", asked)
	}
	contains(t, asked[0].detail, "Create Extension with AI", "starts with “a pomodoro timer”", "you still send it")
	contains(t, result.Text, "waits in the composer until the user sends it")
	if strings.Contains(result.Text, "pomodoro") {
		t.Fatalf("the journal repeats the prompt to the model: %s", result.Text)
	}

	refused := f.run(openFirst("clipboard history", "anything"))
	contains(t, refused.Text, "takes no prompt")
	if got := palette.openedRefs(); !slices.Equal(got, []string{"host-builder|a pomodoro timer"}) {
		t.Fatalf("opened %v; want only the builder with its prompt", got)
	}
}
