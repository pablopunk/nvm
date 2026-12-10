package codemode

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// prepareExtensionWidgets refuses, without asking, an extension with no widgets and a change to the state it has.
func prepareExtensionWidgets(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.ExtensionWidgetsArgs
	_ = json.Unmarshal(call.Args, &args)
	plan, err := g.planExtension(args.ID, args.Shown)
	switch {
	case err != nil:
		return call, err
	case !plan.extension.HasWidgets:
		return call, fmt.Errorf("%s has no widgets", extensionName(plan.extension))
	case plan.extension.WidgetsShown == args.Shown:
		return call, fmt.Errorf("the widgets of %s are already %s; nothing changed", extensionName(plan.extension), shownOrHidden(args.Shown))
	}
	return call, nil
}

func describeExtensionWidgets(g *gate, _ protocol.ServiceCall) string {
	plan := keptPlan[extensionPlan](g)
	if plan.shown {
		return fmt.Sprintf("Show the widgets of %s under the search field", extensionName(plan.extension))
	}
	return fmt.Sprintf("Hide the widgets of %s from under the search field", extensionName(plan.extension))
}

func journalExtensionWidgets(g *gate, _ protocol.ServiceCall, _ protocol.ServiceReply) string {
	plan := keptPlan[extensionPlan](g)
	return fmt.Sprintf("made the widgets of %s %s (the user allowed it)", extensionName(plan.extension), shownOrHidden(plan.shown))
}

// showsExtensionWidgets reports whether the call shows an extension's widgets, which starts its renderer.
func showsExtensionWidgets(g *gate) bool {
	return keptPlan[extensionPlan](g).shown
}

// widgetOrderPlan is the extensions a reorder names, in the order asked for, as the host lists them.
type widgetOrderPlan struct {
	extensions []api.ExtensionRecord
}

// prepareWidgetOrder refuses, without asking, an unknown id, an extension with no widgets and an id named twice.
func prepareWidgetOrder(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.ExtensionWidgetOrderArgs
	_ = json.Unmarshal(call.Args, &args)
	var plan widgetOrderPlan
	defer func() { keepPlan(g, plan) }()
	if g.extensions == nil {
		return call, errExtensionsUnavailable
	}
	if len(args.IDs) == 0 {
		return call, fmt.Errorf("name at least one extension with widgets")
	}
	byID := map[string]api.ExtensionRecord{}
	for _, extension := range g.extensions.List() {
		byID[extension.ID] = extension
	}
	seen := map[string]bool{}
	for _, id := range args.IDs {
		extension, ok := byID[id]
		switch {
		case !ok:
			return call, fmt.Errorf("no extension has the id %q; list them first", id)
		case !extension.HasWidgets:
			return call, fmt.Errorf("%s has no widgets", extensionName(extension))
		case seen[id]:
			return call, fmt.Errorf("%s is named twice", extensionName(extension))
		}
		seen[id] = true
		plan.extensions = append(plan.extensions, extension)
	}
	return call, nil
}

func describeWidgetOrder(g *gate, _ protocol.ServiceCall) string {
	return "Put these widgets first under the search field, in order: " + widgetOrderNames(keptPlan[widgetOrderPlan](g))
}

func journalWidgetOrder(g *gate, _ protocol.ServiceCall, _ protocol.ServiceReply) string {
	return "put these widgets first, in order: " + widgetOrderNames(keptPlan[widgetOrderPlan](g)) + " (the user allowed it)"
}

func widgetOrderNames(plan widgetOrderPlan) string {
	names := make([]string, len(plan.extensions))
	for i, extension := range plan.extensions {
		names[i] = extensionName(extension)
	}
	return strings.Join(names, ", ")
}
