package manager

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
)

func newWidgetsHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	if err := h.m.Install("acme.widgets", fixtureContents(t, "acme.widgets"), true); err != nil {
		t.Fatalf("Install: %v", err)
	}
	h.waitRunning("acme.widgets")
	return h
}

func renderWidgets(t *testing.T, h *harness) ([]api.Widget, *api.Failure) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	widgets, failure, err := h.m.Widgets(ctx, "acme.widgets")
	if err != nil {
		t.Fatalf("Widgets: %v", err)
	}
	return widgets, failure
}

func runWidgetAction(t *testing.T, h *harness, action string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if _, failure, err := h.m.Run(ctx, "acme.widgets", api.Invocation{Ref: api.ActionRef{ID: action}}); err != nil || failure != nil {
		t.Fatalf("Run %s: err %v failure %+v", action, err, failure)
	}
}

func TestWidgetExtensionIsListedAndRendersEveryCardShape(t *testing.T) {
	h := newWidgetsHarness(t)
	if listed := h.m.WidgetExtensions(); len(listed) != 1 || listed[0] != "acme.widgets" {
		t.Fatalf("WidgetExtensions = %v", listed)
	}
	widgets, failure := renderWidgets(t, h)
	if failure != nil || len(widgets) != 3 {
		t.Fatalf("Widgets = %+v, failure %+v", widgets, failure)
	}
	if widgets[0].Stat == nil || widgets[0].Stat.Value != "15°" || len(widgets[0].Actions) == 0 || widgets[1].Media == nil ||
		widgets[1].Media.Progress == nil || widgets[2].List == nil || len(widgets[2].List.Items) != 2 {
		t.Fatalf("cards = %+v", widgets)
	}
}

func TestWidgetActionChangesTheNextRender(t *testing.T) {
	h := newWidgetsHarness(t)
	runWidgetAction(t, h, "bump")
	if widgets, _ := renderWidgets(t, h); len(widgets) == 0 || widgets[0].Stat == nil || widgets[0].Stat.Value != "16°" {
		t.Fatalf("after bump = %+v", widgets)
	}
	runWidgetAction(t, h, "empty")
	if widgets, failure := renderWidgets(t, h); failure != nil || len(widgets) != 0 {
		t.Fatalf("empty = %+v, failure %+v", widgets, failure)
	}
}

func TestFailingWidgetRenderIsAFailure(t *testing.T) {
	h := newWidgetsHarness(t)
	runWidgetAction(t, h, "break")
	if widgets, failure := renderWidgets(t, h); failure == nil || widgets != nil {
		t.Fatalf("broken render = %+v, failure %+v", widgets, failure)
	}
}

func TestRichWidgetsRenderRingsAChartAndAPagedList(t *testing.T) {
	h := newWidgetsHarness(t)
	if widgets, _ := renderWidgets(t, h); len(widgets[2].List.Items) == 0 || widgets[2].List.Items[0].Action == nil || len(widgets[0].Actions) != 3 {
		t.Fatalf("plain cards lack row or card actions: %+v", widgets)
	}
	runWidgetAction(t, h, "rich")
	widgets, failure := renderWidgets(t, h)
	if failure != nil || len(widgets) != 3 || widgets[0].Gauge == nil || len(widgets[0].Gauge.Rings) != 2 || widgets[1].Trend == nil ||
		widgets[2].List == nil || len(widgets[2].List.Items) <= api.WidgetPageRows {
		t.Fatalf("rich = %+v, failure %+v", widgets, failure)
	}
	if err := api.ValidateWidgets(widgets); err != nil {
		t.Fatalf("rich cards are invalid: %v", err)
	}
}

func TestLongWidgetsAreValidAtTheirLimits(t *testing.T) {
	h := newWidgetsHarness(t)
	runWidgetAction(t, h, "long")
	widgets, failure := renderWidgets(t, h)
	if failure != nil || len(widgets) != 3 || widgets[1].List == nil || widgets[1].List.Items[0].Badge != "PR 45210" {
		t.Fatalf("long = %+v, failure %+v", widgets, failure)
	}
}

// TestRefusedCardsAskForAnUpdateWhileAFailedRenderDoesNot keeps the two failures apart: a card the host refuses is an
// invalid-input failure that names the rule, and the extension's own failure is not, so the strip rides it out.
func TestRefusedCardsAskForAnUpdateWhileAFailedRenderDoesNot(t *testing.T) {
	h := newWidgetsHarness(t)
	runWidgetAction(t, h, "refuse")
	if _, failure := renderWidgets(t, h); failure == nil || failure.Code != api.CodeInvalid || !strings.Contains(failure.Message, "has no type") {
		t.Fatalf("refused render failure = %+v; want invalid input naming the card", failure)
	}
	runWidgetAction(t, h, "fix")
	runWidgetAction(t, h, "break")
	if _, failure := renderWidgets(t, h); failure == nil || failure.Code == api.CodeInvalid {
		t.Fatalf("failed render failure = %+v; want a failure that is not invalid input", failure)
	}
}

// TestOldWidgetSourceIsListedAndRefusedWithSafeGuidance is an extension written against the card fields before the
// closed card types: its source no longer compiles, so the strip still lists it and its render is the invalid-input
// failure that asks for an update, with host-authored guidance.
func TestOldWidgetSourceIsListedAndRefusedWithSafeGuidance(t *testing.T) {
	h := newHarness(t)
	if err := h.m.Install("acme.oldwidgets", fixtureContents(t, "acme.oldwidgets"), true); err != nil {
		t.Fatalf("Install: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if err := h.m.WaitFor(ctx, "acme.oldwidgets", func(s supervisor.Status) bool { return s.State == supervisor.StateBroken }); err != nil {
		t.Fatalf("waiting for broken: %v", err)
	}
	if listed := h.m.WidgetExtensions(); !slices.Equal(listed, []string{"acme.oldwidgets"}) {
		t.Fatalf("WidgetExtensions = %v; want the broken widget extension", listed)
	}
	widgets, failure, err := h.m.Widgets(ctx, "acme.oldwidgets")
	if err != nil || widgets != nil || failure == nil || failure.Code != api.CodeInvalid || !strings.Contains(failure.Message, "source does not load") || strings.Contains(failure.Message, "Title") {
		t.Fatalf("Widgets = %+v, %+v, %v; want an invalid-input failure with safe guidance", widgets, failure, err)
	}
}

// TestBrokenSourceWithoutWidgetsIsNotAWidgetExtension keeps a broken extension that never drew widgets out of the strip.
func TestBrokenSourceWithoutWidgetsIsNotAWidgetExtension(t *testing.T) {
	h := newHarness(t)
	if err := h.m.Install("acme.syntax", fixtureContents(t, "acme.syntax"), true); err != nil {
		t.Fatalf("Install: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if err := h.m.WaitFor(ctx, "acme.syntax", func(s supervisor.Status) bool { return s.State == supervisor.StateBroken }); err != nil {
		t.Fatalf("waiting for broken: %v", err)
	}
	if listed := h.m.WidgetExtensions(); len(listed) != 0 {
		t.Fatalf("WidgetExtensions = %v; want none", listed)
	}
}

func TestWidgetPreviewWaitsForStartupAndCallsWidgetsOnce(t *testing.T) {
	runtime := &widgetStartupProbe{state: supervisor.StateStarting}
	m, id, _ := contextProbeManager(false, runtime)
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if _, failure, err := m.WidgetsAfterStartup(ctx, id); err != nil || failure != nil {
		t.Fatalf("preview: %v, %v", failure, err)
	}
	if runtime.calls != 1 || runtime.calledWhileStarting {
		t.Fatalf("runtime called %d times, called during startup = %v", runtime.calls, runtime.calledWhileStarting)
	}
}

type widgetStartupProbe struct {
	runner
	state               supervisor.State
	calls               int
	calledWhileStarting bool
}

func (p *widgetStartupProbe) Status() supervisor.Status { return supervisor.Status{State: p.state} }

func (p *widgetStartupProbe) WaitFor(ctx context.Context, pred func(supervisor.Status) bool) error {
	if !pred(p.Status()) {
		p.state = supervisor.StateRunning
	}
	if pred(p.Status()) {
		return nil
	}
	<-ctx.Done()
	return ctx.Err()
}

func (p *widgetStartupProbe) Call(_ context.Context, method, _ string, _ *api.Invocation) (protocol.Response, error) {
	p.calls++
	p.calledWhileStarting = p.state == supervisor.StateStarting
	if method != protocol.MethodWidgets {
		return protocol.Response{}, fmt.Errorf("unexpected method %s", method)
	}
	return protocol.Response{Data: []byte("[]")}, nil
}

func TestBrokenWidgetDraftOmitsRawLoadDiagnostics(t *testing.T) {
	const secret = "sk-live-PRIVATE123"
	h := newHarness(t)
	source := "package oldwidgets\nimport \"github.com/pablopunk/nvm/native/internal/ext/api\"\n" +
		"func init() { panic(\"/private/folder/" + secret + "\") }\n" +
		"func Widgets(ctx api.Context) ([]api.Widget, error) { return nil, nil }"
	if err := h.m.Install("acme.oldwidgets", fixtureContents(t, "acme.oldwidgets", source), true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	_, failure, err := h.m.WidgetsAfterStartup(ctx, "acme.oldwidgets")
	if err != nil || failure == nil || failure.Code != api.CodeInvalid {
		t.Fatalf("broken preview = %v, %v", failure, err)
	}
	// The strip's update draft quotes this message; widgetcard is not imported here because the test binary is every
	// fixture's child process, and the UI packages it pulls in slow each child's start.
	if reason := failure.Message; strings.Contains(reason, secret) || strings.Contains(reason, "/private/") || !strings.Contains(reason, "source does not load") {
		t.Fatalf("unsafe or missing load reason: %q", reason)
	}
}
