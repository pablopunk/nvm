package codemode

import (
	"sort"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/extlink"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// serviceGuide is what the model is told about one service a program may reach. The methods and their classes are not
// listed here: they come from the gate's rule table, so the prompt and the capability index cannot name a call the gate
// refuses, nor leave out one it allows.
type serviceGuide struct {
	service string
	// accessor is the Context method that returns the service, such as Notes for ctx.Notes().
	accessor string
	// reach is the few words the conversation's prompt uses for what the service holds.
	reach string
	// exampleTitle and example are one program the capability index shows. A test runs each against the real gate.
	exampleTitle string
	example      string
}

// serviceGuides are the services a program may reach, in the order the model reads them.
func serviceGuides() []serviceGuide {
	return []serviceGuide{
		{protocol.ServiceNotes, "Notes", "notes", "Create a note", createNoteExample},
		{protocol.ServiceShortcuts, "Shortcuts", "global shortcuts and command aliases", "Set a shortcut (asks the user)", setShortcutExample},
		{protocol.ServiceJobs, "Jobs", "background jobs", "Turn off a background job (asks the user)", turnOffJobExample},
		{protocol.ServiceExtensions, "Extensions", "installed extensions and their widgets", "List the enabled extensions", listEnabledExtensionsExample},
		{protocol.ServicePreferences, "Preferences", "every extension's settings, Nevermind's own included", "Change a setting found by words (asks the user)", changeSettingExample},
		{protocol.ServiceClipboardHistory, "Clipboard", "clipboard history", "Copy a found item back (asks the user)", copyClipboardItemExample},
		{protocol.ServiceTools, "Tools", "the AI tools extensions add, such as snippets and quicklinks", "Call an extension's tool", callExtensionToolExample},
		{protocol.ServicePalette, "Palette", "palette items", "Open Clipboard History (asks the user)", openClipboardHistoryExample},
		{protocol.ServiceDesktopFiles, filesAccessor, "home files", "Save a text file (asks the user)", saveTextFileExample},
		{protocol.ServiceDesktopApps, appsAccessor, "running apps", "Quit an app", quitAppExample},
		{protocol.ServiceDesktopWindows, windowsAccessor, "windows", "Put an app's window on the left half (asks to read titles)", leftHalfExample},
	}
}

// filesAccessor is the accessor chain of the files service, ctx.Desktop().Files().
const filesAccessor = "Desktop().Files"

// indexNotes are what a service's index entry says beyond its classes and api, such as how long a ref lives.
var indexNotes = map[string]string{"Palette": paletteNote, "Extensions": extensionsNote, filesAccessor: filesNote, appsAccessor: appsNote, windowsAccessor: windowsNote}

// extensionsNote is what the index says about extensions beyond their classes: how a reply names one.
var extensionsNote = extlink.ReplyRule() + "\n"

// appsNote is what the index says about app control beyond its classes.
const appsNote = "Paths are the ones List and Search return. Quit asks the app, which may stay to save; Hide is macOS " +
	"only. ForceQuit is macOS only and asks the user every time, listing each process it ends. Use the open_app tool to " +
	"open an app.\n"

// windowsNote is what the index says about windows beyond their classes.
const windowsNote = "Windows reads every window's title, so it asks and makes the turn private; its handles last this " +
	"session. Apply acts on the window the palette opened over. A result with OK false is the host's answer: report " +
	"its Message.\n"

// filesNote is what the index says about file changes beyond their classes.
const filesNote = "Every change asks the user and shows the full path and text. Paths may start with ~. Changes act only " +
	"in the home folder's plain folders, never in hidden, Library, AppData or app folders, and never create folders. " +
	"WriteText fails on an existing file unless overwrite is true. Move never replaces. Trash never deletes for good. " +
	"Use the search_files, list_folder and read_file tools to find and read files.\n"

// paletteNote is what the index says about opening palette items beyond their classes.
const paletteNote = "Open selects an item as the user would, on the page they allowed it from; OpenWithPrompt opens the " +
	"builder's new extension entry (TakesPrompt) with its message box filled in, which the user still sends. A ref works " +
	"only in the chat turn whose Search returned it. After a private read, an item that runs an extension is refused.\n"

// guidedAccessors are the accessors of every guided service.
func guidedAccessors() []string {
	var accessors []string
	for _, guide := range serviceGuides() {
		accessors = append(accessors, guide.accessor)
	}
	return accessors
}

// reachList names what programs reach, in the words of the prompt and of run_program's description.
func reachList() string {
	var parts []string
	for _, guide := range serviceGuides() {
		parts = append(parts, guide.reach)
	}
	return strings.Join(parts[:len(parts)-1], "; ") + "; and " + parts[len(parts)-1]
}

// methodClass is one method of a service and the class the gate gives it.
type methodClass struct {
	method string
	class  string
}

// classDecidedByTheTool is the class the index shows for a call the host classifies from what it runs, such as an
// extension's tool, whose manifest declares its class.
const classDecidedByTheTool = "the tool's own class"

// methodsOf are the methods of a service the gate allows, with their classes, sorted by class and then by name.
func methodsOf(service string) []methodClass {
	var methods []methodClass
	for k, r := range programRules() {
		if k.service != service {
			continue
		}
		class := string(r.class)
		switch {
		case r.indexClass != "":
			class = r.indexClass
		case r.classify != nil:
			class = classDecidedByTheTool
		}
		methods = append(methods, methodClass{method: r.methodName(k.op), class: class})
	}
	sort.Slice(methods, func(i, j int) bool {
		if methods[i].class != methods[j].class {
			return classOrder(methods[i].class) < classOrder(methods[j].class)
		}
		return methods[i].method < methods[j].method
	})
	return methods
}

var classesInIndexOrder = []string{string(ClassRead), string(ClassSensitiveRead), string(ClassWrite), filesClassIndex, string(ClassSetting),
	string(ClassExternal), string(ClassDestructive), classDecidedByTheTool, classOfThePaletteItem}

func classOrder(class string) int {
	for index, known := range classesInIndexOrder {
		if known == class {
			return index
		}
	}
	return len(classesInIndexOrder)
}

// methodName is the api method of the rule's operation: the rule's own name for it, or the operation's.
func (r rule) methodName(op string) string {
	if r.method != "" {
		return r.method
	}
	return methodName(op)
}

// methodName is the api method of a protocol operation: "set-menu-bar-item" is SetMenuBarItem.
func methodName(op string) string {
	var name strings.Builder
	for _, word := range strings.Split(op, "-") {
		if word == "" {
			continue
		}
		name.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}
	return name.String()
}

// Examples of the capability index. Each is a whole program body; capabilities_test.go runs every one against the gate.
const (
	createNoteExample = `note, err := ctx.Notes().CreateWith("# Packing list\n- socks")
if err != nil { return nil, err }
return note.ID, nil`

	setShortcutExample = `for _, c := range ctx.Shortcuts().Bindable() {
	if strings.Contains(strings.ToLower(c.Title), "clipboard history") {
		bound, err := ctx.Shortcuts().Set(c.ActionID, "Command+Shift+V")
		return bound.Label, err
	}
}
return "no such command", nil`

	turnOffJobExample = `for _, j := range ctx.Jobs().List() {
	if strings.Contains(strings.ToLower(j.Title), "index") {
		return j.ID, ctx.Jobs().SetEnabled(j.ID, false)
	}
}
return "no such job", nil`

	listEnabledExtensionsExample = `var titles []string
for _, e := range ctx.Extensions().List() {
	if e.Enabled { titles = append(titles, e.Title) }
}
return titles, nil`

	changeSettingExample = `for _, p := range ctx.Preferences().List("clipboard size") {
	saved, err := ctx.Preferences().Set(p.ExtensionID, p.ID, "500")
	return saved.Value, err
}
return "no such setting", nil`

	copyClipboardItemExample = `items, err := ctx.Clipboard().List(api.ClipboardQuery{Text: "invoice", Limit: 5})
if err != nil || len(items) == 0 { return "nothing found", err }
_, err = ctx.Clipboard().Copy(items[0].ID)
return items[0].Text, err`

	callExtensionToolExample = `for _, t := range ctx.Tools().List("snippets") {
	if t.Name == "search-snippets" {
		return ctx.Tools().Call(t.ExtensionID, t.Name, map[string]any{"query": "sig"})
	}
}
return "no such tool", nil`

	saveTextFileExample = `ref, err := ctx.Desktop().Files().WriteText("~/Documents/packing.txt", "socks\ncharger\n", false)
if err != nil { return nil, err }
return ref.Path, nil`

	quitAppExample = `apps, err := ctx.Desktop().Apps().Search("Music")
if err != nil || len(apps) == 0 { return "not installed", err }
result, err := ctx.Desktop().Apps().Quit(apps[0].Path)
return result, err`

	leftHalfExample = `windows, err := ctx.Desktop().WindowManagement().Windows(api.WindowQuery{AppName: "Safari"})
if err != nil || len(windows) == 0 { return "no Safari window", err }
half := api.Rect{Width: 0.5, Height: 1}
layout := api.WindowLayout{Kind: api.LayoutFraction, Fraction: &half}
result, err := ctx.Desktop().WindowManagement().ApplyTo(windows[0].Handle, layout, api.WindowManagementOptions{})
return result, err`

	openClipboardHistoryExample = `for _, item := range ctx.Palette().Search("clipboard history") {
	if item.Title == "Clipboard History" {
		return item.Title, ctx.Palette().Open(item.Ref)
	}
}
return "not in the palette", nil`
)
