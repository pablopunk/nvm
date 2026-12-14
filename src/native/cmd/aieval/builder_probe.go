package main

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
)

// extensionRuntime is what the host saw when it started the extension and ran it as the palette would.
type extensionRuntime struct {
	Running  bool          `json:"running"`
	Problems []string      `json:"problems,omitempty"`
	Commands []commandRun  `json:"commands"`
	Widgets  *widgetRender `json:"widgets,omitempty"`
	// Search is the extension's answer to the case's query, typed into the palette.
	Search         *searchProbe  `json:"search,omitempty"`
	Failure        string        `json:"failure,omitempty"`
	MenuBars       []api.MenuBar `json:"menuBars,omitempty"`
	MenuBarFailure string        `json:"menuBarFailure,omitempty"`
}

// commandRun is one command the extension declares and, for one that opens a view, what running it returned.
type commandRun struct {
	ID         string        `json:"id"`
	Title      string        `json:"title"`
	Mode       string        `json:"mode,omitempty"`
	Ran        bool          `json:"ran"`
	View       string        `json:"view,omitempty"`
	Items      int           `json:"items,omitempty"`
	Failure    string        `json:"failure,omitempty"`
	Validation string        `json:"validation,omitempty"`
	Millis     float64       `json:"millis"`
	Triggers   []api.Trigger `json:"triggers,omitempty"`
}

// searchProbe is one search of the palette's query: the rows the extension answered within the host's search budget.
type searchProbe struct {
	Query     string   `json:"query"`
	Items     int      `json:"items"`
	Titles    []string `json:"titles,omitempty"`
	Subtitles []string `json:"subtitles,omitempty"`
	Failure   string   `json:"failure,omitempty"`
	Millis    float64  `json:"millis"`
}

// widgetRender is one render of the extension's widgets, as the strip under the search field does it.
type widgetRender struct {
	Count   int      `json:"count"`
	Kinds   []string `json:"kinds"`
	Failure string   `json:"failure,omitempty"`
	Millis  float64  `json:"millis"`
}

// probeTimeout bounds each thing the probe asks of the extension, as the palette bounds what it waits for.
const probeTimeout = 20 * time.Second

// probeExtension starts the extension the turn installed and uses it as the palette would: it lists its commands, runs
// each one that opens a view, and renders its widgets once. A command that runs in the background or opens nothing is
// listed but not run, so the probe changes nothing outside the extension.
func probeExtension(m *manager.Manager, id string, c builderCase) *extensionRuntime {
	runtime := &extensionRuntime{}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	err := m.WaitFor(ctx, id, func(s supervisor.Status) bool {
		return s.State == supervisor.StateRunning || s.State == supervisor.StateFailed
	})
	for _, listing := range m.List() {
		if listing.ID == id {
			runtime.Problems = listing.Problems
			runtime.Running = listing.Runtime.State == supervisor.StateRunning
		}
	}
	if err != nil {
		runtime.Failure = err.Error()
	}
	if !runtime.Running {
		return runtime
	}
	for _, declared := range m.Commands(context.Background()) {
		if declared.ExtensionID != id {
			continue
		}
		if declared.Failure != nil {
			runtime.Failure = string(declared.Failure.Code) + ": " + declared.Failure.Message
		}
		for _, command := range declared.Commands {
			runtime.Commands = append(runtime.Commands, runCommand(m, id, command))
		}
	}
	runtime.Widgets = renderWidgets(m, id)
	if c.query != "" {
		runtime.Search = searchFor(m, id, c.query)
	}
	if c.kind == "menubar" {
		ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
		defer cancel()
		bars, failure, err := m.MenuBars(ctx, id)
		runtime.MenuBars = bars
		switch {
		case err != nil:
			runtime.MenuBarFailure = err.Error()
		case failure != nil:
			runtime.MenuBarFailure = string(failure.Code) + ": " + failure.Message
		}
	}
	return runtime
}

// searchFor types query into the palette, as the user would, and keeps the extension's answer.
func searchFor(m *manager.Manager, id, query string) *searchProbe {
	probe := &searchProbe{Query: query}
	started := time.Now()
	for _, result := range m.Search(context.Background(), query) {
		if result.ExtensionID != id {
			continue
		}
		probe.Millis = float64(time.Since(started).Microseconds()) / 1000
		probe.Items = len(result.Items)
		for _, item := range result.Items {
			if len(probe.Titles) < 5 {
				probe.Titles = append(probe.Titles, item.Title)
				probe.Subtitles = append(probe.Subtitles, item.Subtitle)
			}
		}
		if result.Failure != nil {
			probe.Failure = string(result.Failure.Code) + ": " + result.Failure.Message
		}
		return probe
	}
	probe.Failure = "the extension answered no search"
	return probe
}

func runCommand(m *manager.Manager, id string, command api.Command) commandRun {
	run := commandRun{ID: command.ID, Title: command.Title, Mode: string(command.Mode), Triggers: command.Triggers}
	if err := command.Validate(); err != nil {
		run.Validation = err.Error()
	}
	if command.Mode != "" && command.Mode != api.ModeView {
		return run
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	started := time.Now()
	result, failure, err := m.RunCommand(ctx, id, api.Invocation{Ref: api.ActionRef{ID: command.ID}})
	run.Millis = float64(time.Since(started).Microseconds()) / 1000
	run.Ran = true
	switch {
	case err != nil:
		run.Failure = err.Error()
	case failure != nil:
		run.Failure = string(failure.Code) + ": " + failure.Message
	case result.View != nil:
		run.View = string(result.View.Kind)
		run.Items = viewItems(*result.View)
	}
	return run
}

// checkBuilderSurface checks what the host actually received. Higher-level behavior is assessed separately.
func checkBuilderSurface(c builderCase, r *extensionRuntime) []string {
	if !r.Running {
		return []string{"extension did not start"}
	}
	if r.Failure != "" {
		return []string{r.Failure}
	}
	if c.query != "" {
		if r.Search == nil || r.Search.Failure != "" || r.Search.Items == 0 {
			return []string{"no usable search result for " + c.query}
		}
		if c.answer != "" && !strings.Contains(strings.Join(r.Search.Titles, " ")+" "+strings.Join(r.Search.Subtitles, " "), c.answer) {
			return []string{"search result omitted " + c.answer}
		}
		return nil
	}
	switch c.kind {
	case "widget":
		if r.Widgets != nil && r.Widgets.Count > 0 && r.Widgets.Failure == "" {
			return nil
		}
		return []string{"the extension returned no usable widget"}
	case "menubar":
		if r.MenuBarFailure != "" {
			return []string{r.MenuBarFailure}
		}
		if len(r.MenuBars) > 0 {
			return nil
		}
		return []string{"the extension returned no menu bar item"}
	case "automation":
		for _, command := range r.Commands {
			for _, trigger := range command.Triggers {
				if trigger.Type == api.TriggerSchedule {
					return nil
				}
			}
		}
		return []string{"no schedule was declared on a command"}
	case "action":
		if len(r.Commands) > 0 {
			return nil
		}
		return []string{"the extension declared no command"}
	default:
		for _, command := range r.Commands {
			if command.Failure == "" && command.View != "" && (c.kind != "list" || command.View == string(api.ViewList)) {
				return nil
			}
		}
		if c.kind == "list" {
			return []string{"the extension returned no usable list view"}
		}
		return []string{"the extension returned no usable command view"}
	}
}

func renderWidgets(m *manager.Manager, id string) *widgetRender {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	started := time.Now()
	widgets, failure, err := m.Widgets(ctx, id)
	render := &widgetRender{Millis: float64(time.Since(started).Microseconds()) / 1000, Count: len(widgets)}
	switch {
	case err != nil:
		render.Failure = err.Error()
	case failure != nil:
		if (failure.Code == api.CodeUnsupported || failure.Code == api.CodeUnavailable) && len(widgets) == 0 {
			return nil
		}
		render.Failure = string(failure.Code) + ": " + failure.Message
	}
	for _, widget := range widgets {
		render.Kinds = append(render.Kinds, widgetKind(widget))
	}
	if render.Count == 0 && render.Failure == "" {
		return nil
	}
	return render
}

// widgetKind names the card type a widget fills.
func widgetKind(widget api.Widget) string {
	switch {
	case widget.Stat != nil:
		return "stat"
	case widget.List != nil:
		return "list"
	case widget.Gauge != nil:
		return "gauge"
	case widget.Trend != nil:
		return "trend"
	case widget.Media != nil:
		return "media"
	}
	return "none"
}

// viewItems counts the rows, tiles or fields a view opened with.
func viewItems(view api.View) int {
	data, _ := json.Marshal(view)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(data, &fields)
	for _, name := range []string{"items", "fields", "sections"} {
		var list []json.RawMessage
		if json.Unmarshal(fields[name], &list) == nil && len(list) > 0 {
			return len(list)
		}
	}
	return 0
}
