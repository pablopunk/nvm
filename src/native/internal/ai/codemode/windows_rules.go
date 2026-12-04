package codemode

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// windowsAccessor is the accessor chain of the window service, ctx.Desktop().WindowManagement().
const windowsAccessor = "Desktop().WindowManagement"

// windowsRules are the window operations a program may use, through the same desktop.windows operations, rate limit
// and desktop admission an extension's call meets. Listing windows reads the titles of every app's windows, which can
// name private documents and messages: it asks, and makes the turn private. Displays are not private. Moving, resizing
// and focusing a window, or switching desktops, is undone as easily as it is done, so it runs without asking, as Quit
// and Hide do.
func windowsRules() map[key]rule {
	op := func(name string) key { return key{protocol.ServiceDesktopWindows, name} }
	return map[key]rule{
		op(protocol.OpDisplays): {class: ClassRead, label: "Listing displays", describe: describeNothing, journal: journalNone},
		op(protocol.OpWindows): {class: ClassSensitiveRead, label: "Reading window titles", describe: describeWindowListing,
			journal: journalNone},
		op(protocol.OpFocus): {class: ClassWrite, label: "Focusing a window", describe: describeNothing,
			journal: journalWindowResult("focused a window")},
		op(protocol.OpFocusNeighbor): {class: ClassWrite, label: "Focusing a nearby window", describe: describeFocusNeighbor,
			journal: journalWindowResult("focused the nearby window")},
		op(protocol.OpApply): {class: ClassWrite, label: "Arranging the front window", describe: describeLayoutOf(applyLayout),
			journal: journalWindowResult("arranged the front window")},
		op(protocol.OpApplyTo): {class: ClassWrite, label: "Arranging a window", describe: describeLayoutOf(applyToLayout),
			journal: journalWindowResult("arranged a window")},
		op(protocol.OpSwitchDesktop): {class: ClassWrite, label: "Switching desktop", describe: describeDesktopSwitch,
			journal: journalWindowResult("switched desktop")},
	}
}

// describeWindowListing says whose window titles a listing reads: every app's, or those the query narrows to.
func describeWindowListing(_ *gate, call protocol.ServiceCall) string {
	var query api.WindowQuery
	_ = json.Unmarshal(call.Args, &query)
	var narrowed []string
	if query.AppName != "" {
		narrowed = append(narrowed, fmt.Sprintf("of apps named “%s”", clip(query.AppName, 60)))
	}
	if query.AppID != "" {
		narrowed = append(narrowed, fmt.Sprintf("of the app %s", quotedPath(clip(query.AppID, 80))))
	}
	if query.Title != "" {
		narrowed = append(narrowed, fmt.Sprintf("titled like “%s”", clip(query.Title, 60)))
	}
	if len(narrowed) == 0 {
		return "Read the titles of every app's open windows"
	}
	return "Read the titles of open windows " + strings.Join(narrowed, " and ")
}

func describeFocusNeighbor(_ *gate, call protocol.ServiceCall) string {
	var args protocol.FocusNeighborArgs
	_ = json.Unmarshal(call.Args, &args)
	return "Focus the window to the " + windowWord(args.Direction, "left", "right", "up", "down")
}

func describeDesktopSwitch(_ *gate, call protocol.ServiceCall) string {
	var args protocol.SwitchDesktopArgs
	_ = json.Unmarshal(call.Args, &args)
	return "Switch to the " + windowWord(args.Direction, "next", "previous") + " desktop"
}

func applyLayout(raw json.RawMessage) api.WindowLayout {
	var args protocol.ApplyArgs
	_ = json.Unmarshal(raw, &args)
	return args.Layout
}

func applyToLayout(raw json.RawMessage) api.WindowLayout {
	var args protocol.ApplyToArgs
	_ = json.Unmarshal(raw, &args)
	return args.Layout
}

// describeLayoutOf names the layout a call applies by its kind, which the host validates, never by the program's words.
func describeLayoutOf(layoutOf func(json.RawMessage) api.WindowLayout) func(*gate, protocol.ServiceCall) string {
	return func(_ *gate, call protocol.ServiceCall) string {
		layout := layoutOf(call.Args)
		if layout.Validate() != nil {
			return "An unreadable layout"
		}
		return "Layout: " + string(layout.Kind)
	}
}

// windowWord is the program's word when it is one of the host's known words, so a row never shows other text.
func windowWord(word string, known ...string) string {
	for _, candidate := range known {
		if word == candidate {
			return word
		}
	}
	return "given direction"
}

// windowOutcome is the part of a window result the journal reads: whether the host did it, and the host's reason.
type windowOutcome struct {
	OK      bool   `json:"ok"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
}

// journalWindowResult says what the host did: a window result that is not OK is an answer, not a failure, so the
// journal names its reason.
func journalWindowResult(done string) func(*gate, protocol.ServiceCall, protocol.ServiceReply) string {
	return func(_ *gate, _ protocol.ServiceCall, reply protocol.ServiceReply) string {
		var result windowOutcome
		_ = json.Unmarshal(reply.Data, &result)
		switch {
		case !result.OK && result.Reason != "":
			return fmt.Sprintf("not done: the host answered %s", clip(result.Reason, 40))
		case !result.OK:
			return "not done"
		case result.Outcome == "partial":
			return done + ", partly: the app limited the frame"
		}
		return done
	}
}
