package main

import (
	"fmt"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// SearchItems answers one query per desktop service. Each row's title says what the host answered, so a rig journey
// can read the outcome from the palette.
func SearchItems(ctx api.Context, query string) ([]api.Item, error) {
	if query == clearQuery {
		return []api.Item{{ID: clearActionID, Title: "Fixture clear history", Primary: &api.Action{Kind: api.ActionRun, Title: "Fixture clear history", Ref: &api.ActionRef{ID: clearActionID}}}}, nil
	}
	if query == copyHTMLQuery {
		return []api.Item{{ID: copyHTMLActionID, Title: "Fixture copy HTML", Primary: &api.Action{Kind: api.ActionRun, Title: "Fixture copy HTML", Ref: &api.ActionRef{ID: copyHTMLActionID}}}}, nil
	}
	check, ok := checks[query]
	if !ok {
		return nil, nil
	}
	return []api.Item{{ID: query, Title: check(ctx)}}, nil
}

var checks = map[string]func(api.Context) string{
	"menus":     menusCheck,
	"clipboard": clipboardCheck,
	"windows":   windowsCheck,
	"apps":      appsCheck,
	"frontmost": frontmostCheck,
	"notify":    notifyCheck,
	"history":   historyCheck,
	"shortcuts": shortcutsCheck,
	"system":    systemCheck,
	"ocr":       ocrCheck,
	"files":     filesCheck,
	"links":     linksCheck,
}

const fixtureClipboardText = "nvm desktop fixture"

// clearQuery and clearActionID name the row that clears clipboard history. The fixture does not declare a
// confirmation: the host must ask the user anyway, which is what the rig journey checks.
const (
	clearQuery    = "fixture clear"
	clearActionID = "clear-history"
)

// copyHTMLQuery and copyHTMLActionID name the row that copies formatted text, so clipboard history holds an HTML item.
const (
	copyHTMLQuery    = "fixture html"
	copyHTMLActionID = "copy-html"
)

// RunAction clears clipboard history when the user runs the clear row, which the host asks about before the call runs,
// and copies formatted text when the user runs the copy row. The text ends with a stamp, so each run is a new copy.
func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	switch in.Ref.ID {
	case clearActionID:
		_, err := ctx.Clipboard().Clear(nil, 0)
		return api.Result{}, err
	case copyHTMLActionID:
		stamp := strconv.FormatInt(ctx.Clock().Now().UnixNano(), 36)
		err := ctx.Desktop().Clipboard().Write(api.ClipboardContent{Type: "html", HTML: "<b>rig html bold</b> " + stamp, Text: "rig html bold " + stamp})
		return api.Result{}, err
	}
	return api.Result{}, fmt.Errorf("unknown action %q", in.Ref.ID)
}

func clipboardCheck(ctx api.Context) string {
	if err := ctx.Desktop().Clipboard().WriteText(fixtureClipboardText, false); err != nil {
		return "clipboard write failed: " + err.Error()
	}
	text, err := ctx.Desktop().Clipboard().ReadText()
	if err != nil {
		return "clipboard read failed: " + err.Error()
	}
	return "clipboard read=" + text
}

func windowsCheck(ctx api.Context) string {
	windows, err := ctx.Desktop().WindowManagement().Windows(api.WindowQuery{})
	if err != nil {
		return "windows failed: " + err.Error()
	}
	return fmt.Sprintf("windows listed=%d", len(windows))
}

func appsCheck(ctx api.Context) string {
	apps, err := ctx.Desktop().Apps().List()
	if err != nil {
		return "apps failed: " + err.Error()
	}
	return fmt.Sprintf("apps listed=%t", len(apps) > 0)
}

func frontmostCheck(ctx api.Context) string {
	app, err := ctx.Desktop().Apps().Frontmost()
	if err != nil {
		return "frontmost failed: " + err.Error()
	}
	return fmt.Sprintf("frontmost named=%t", app.Name != "")
}

// notifyCheck shows one notification. The host shows it only when the extension declares system.
func notifyCheck(ctx api.Context) string {
	err := ctx.System().Notify("Nevermind fixture", "Shown by the desktop fixture")
	return fmt.Sprintf("notify shown=%t", err == nil)
}

func historyCheck(ctx api.Context) string {
	entries, err := ctx.Clipboard().List(api.ClipboardQuery{Limit: 10})
	if err != nil {
		return "history failed: " + err.Error()
	}
	return fmt.Sprintf("history entries=%d", len(entries))
}

func shortcutsCheck(ctx api.Context) string {
	return "shortcuts palette=" + ctx.Shortcuts().Palette().Accelerator
}

func systemCheck(ctx api.Context) string {
	return fmt.Sprintf("system os=%s ocr=%t", ctx.System().OS(), ctx.System().HasCapability("ocr"))
}

// ocrCheck reads a file that is not an image, which the host refuses before any engine runs.
func ocrCheck(ctx api.Context) string {
	_, err := ctx.OCR().Image(api.OCRInput{Source: "/etc/hostname"}, api.OCROptions{})
	return fmt.Sprintf("ocr refused=%t", err != nil)
}

// filesCheck asks to open a relative path, which the host refuses.
func filesCheck(ctx api.Context) string {
	err := ctx.Desktop().Files().Open("notes.txt")
	return fmt.Sprintf("files refused=%t", err != nil)
}

// linksCheck asks to open a file URL as a link, which the host refuses before any browser starts.
func linksCheck(ctx api.Context) string {
	err := ctx.Desktop().Shell().OpenExternal("file:///etc/hostname")
	return fmt.Sprintf("links refused=%t", err != nil)
}

func menusCheck(ctx api.Context) string {
	snapshot, err := ctx.Desktop().Menus().Snapshot()
	if err != nil {
		return "menus refused"
	}
	if len(snapshot.Items) != 1 {
		return "menus wrong count"
	}
	item := snapshot.Items[0]
	err = ctx.Desktop().Menus().Invoke(item.Handle)
	return fmt.Sprintf("menus %s %s %v %s %t %t loading=%t invoked=%t", item.Handle, item.Title, item.Path, item.Shortcut, item.Enabled, item.Checked, snapshot.Loading, err == nil)
}
