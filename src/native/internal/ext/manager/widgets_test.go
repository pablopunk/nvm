package manager

import (
	"context"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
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
