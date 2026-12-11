package scriptcommands

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// fakeFiles serves a folder of files and records the writes.
type fakeFiles struct {
	api.Files
	files  map[string]string
	roots  [][]string
	writes map[string]string
}

func (f *fakeFiles) Find(roots []string, _ api.FindOptions) ([]api.FileRef, error) {
	f.roots = append(f.roots, roots)
	var refs []api.FileRef
	for path, text := range f.files {
		refs = append(refs, api.FileRef{Path: path, Name: path, Size: int64(len(text))})
	}
	return refs, nil
}

func (f *fakeFiles) ReadText(path string) (string, error) {
	text, ok := f.files[path]
	if !ok {
		return "", api.ErrNotFound
	}
	return text, nil
}

func (f *fakeFiles) WriteText(path, text string, overwrite bool) (api.FileRef, error) {
	if _, exists := f.files[path]; exists && !overwrite {
		return api.FileRef{}, errors.New("exists")
	}
	f.files[path] = text
	f.writes[path] = text
	return api.FileRef{Path: path, Name: path}, nil
}

func (f *fakeFiles) Metadata(path string) (api.FileRef, error) {
	if _, ok := f.files[path]; ok {
		return api.FileRef{Path: path}, nil
	}
	return api.FileRef{}, api.ErrNotFound
}

// ranProcess is one process the fake shell was asked to start.
type ranProcess struct {
	command string
	args    []string
	options api.ShellOptions
}

// fakeShell records every process and answers the scripted result.
type fakeShell struct {
	api.Shell
	ran    []ranProcess
	result api.ShellResult
	err    error
}

func (s *fakeShell) Exec(command string, args []string, options api.ShellOptions) (api.ShellResult, error) {
	s.ran = append(s.ran, ranProcess{command, args, options})
	return s.result, s.err
}

func (s *fakeShell) Script(string, api.ShellOptions) (api.ShellResult, error) {
	return api.ShellResult{}, nil
}

type fakeDesktop struct {
	api.Desktop
	files *fakeFiles
	shell *fakeShell
}

func (d fakeDesktop) Files() api.Files { return d.files }
func (d fakeDesktop) Shell() api.Shell { return d.shell }

type fakeStorage struct {
	api.Storage
	values map[string]string
}

func (s fakeStorage) Get(key string, into any) (bool, error) {
	value, ok := s.values[key]
	if ok {
		*(into.(*string)) = value
	}
	return ok, nil
}

func (s fakeStorage) Set(key string, value any) error {
	s.values[key] = value.(string)
	return nil
}

type fakeSettings struct {
	api.Settings
	values map[string]string
}

func (s fakeSettings) Get(id string, into any) error {
	*(into.(*string)) = s.values[id]
	return nil
}

func (s fakeSettings) Set(id string, value any) error {
	s.values[id] = value.(string)
	return nil
}

type fakeViews struct {
	api.Views
	invalidated *int
}

func (v fakeViews) InvalidateRoot() { *v.invalidated++ }

type fakeInput struct{ api.Input }

func (fakeInput) Prompt(spec api.PromptSpec) api.Action {
	return api.Action{Kind: api.ActionRun, Title: spec.Title, Ref: spec.Action.Ref, DismissAfterRun: spec.Action.DismissAfterRun, Subtitle: "prompt:" + spec.Fields[0].ID}
}

// world is a fake host with scripts on disk.
type world struct {
	api.Context
	files       *fakeFiles
	shell       *fakeShell
	storage     fakeStorage
	settings    fakeSettings
	invalidated *int
}

func (w world) Std() context.Context   { return context.Background() }
func (w world) Desktop() api.Desktop   { return fakeDesktop{files: w.files, shell: w.shell} }
func (w world) Storage() api.Storage   { return w.storage }
func (w world) Settings() api.Settings { return w.settings }
func (w world) Views() api.Views       { return fakeViews{invalidated: w.invalidated} }
func (w world) Input() api.Input       { return fakeInput{} }

func newWorld(files map[string]string) world {
	return world{
		files: &fakeFiles{files: files, writes: map[string]string{}}, shell: &fakeShell{},
		storage: fakeStorage{values: map[string]string{}}, settings: fakeSettings{values: map[string]string{}}, invalidated: new(int),
	}
}

const (
	compactPath = "/s/greet.sh"
	fullPath    = "/s/notes.sh"
	inlinePath  = "/s/clock.sh"
	silentPath  = "/s/quiet.sh"
)

func fixtureScripts() map[string]string {
	return map[string]string{
		compactPath: "#!/bin/sh\n# @raycast.title Greet\n# @raycast.mode compact\n# @raycast.argument1 {\"type\":\"text\",\"placeholder\":\"Name\"}\n# @raycast.argument2 {\"type\":\"text\",\"placeholder\":\"Mood\",\"optional\":true}\n",
		fullPath:    "# @nevermind.title Notes\n# @nevermind.mode fullOutput\n# @raycast.packageName Tools\n",
		inlinePath:  "# @raycast.title Clock\n# @raycast.mode inline\n# @raycast.refreshTime 30s\n",
		silentPath:  "# @raycast.title Quiet\n# @raycast.mode silent\n",
		"/s/readme": "just notes, not a script\n",
	}
}

func commandsByTitle(t *testing.T, w world) map[string]api.Command {
	t.Helper()
	commands, err := Extension{}.Commands(w)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]api.Command{}
	for _, command := range commands {
		if err := command.Validate(); err != nil {
			t.Fatalf("%s: %v", command.Title, err)
		}
		out[command.Title] = command
	}
	return out
}

func run(t *testing.T, w world, in api.Invocation) api.Result {
	t.Helper()
	result, err := Extension{}.RunAction(w, in)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestCommandsListOneRowPerScriptWithModeTriggersAndArguments(t *testing.T) {
	w := newWorld(fixtureScripts())
	commands := commandsByTitle(t, w)
	for _, title := range []string{"Greet", "Notes", "Clock", "Quiet", "Create Script Command", "Add Script Folder", "Refresh Script Commands"} {
		if _, ok := commands[title]; !ok {
			t.Fatalf("no command %q in %v", title, commands)
		}
	}
	if len(commands) != 7 {
		t.Fatalf("commands = %d, want the four scripts and three of the built-in's own", len(commands))
	}
	greet, notes, clock := commands["Greet"], commands["Notes"], commands["Clock"]
	if greet.Mode != api.ModeView || len(greet.Arguments) != 2 || !greet.Arguments[0].Required || greet.Arguments[1].Required {
		t.Fatalf("greet = %+v, want a view command with a required and an optional argument", greet)
	}
	if notes.Mode != api.ModeView || notes.Subtitle != "Tools" {
		t.Fatalf("notes = %+v", notes)
	}
	if clock.Mode != api.ModeNoView || len(clock.Triggers) != 1 || clock.Triggers[0].Every != "30s" {
		t.Fatalf("clock = %+v, want a no-view command refreshed every 30s", clock)
	}
	if commands["Quiet"].Mode != api.ModeNoView || len(commands["Quiet"].Triggers) != 0 {
		t.Fatalf("quiet = %+v", commands["Quiet"])
	}
	changed := commands["Refresh Script Commands"]
	if changed.Triggers[0].Type != api.TriggerFilesChanged || changed.Triggers[0].Roots[0] != DefaultDirectory {
		t.Fatalf("changed = %+v, want a files.changed watch of the default folder", changed)
	}
}

func TestSettingsFoldersAreScannedAndWatched(t *testing.T) {
	w := newWorld(fixtureScripts())
	w.settings.values[DirectoriesSettingID] = " /extra , /more,/extra"
	commands := commandsByTitle(t, w)
	want := []string{DefaultDirectory, "/extra", "/more"}
	if got := commands["Refresh Script Commands"].Triggers[0].Roots; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("watched roots = %v, want %v", got, want)
	}
	if got := w.files.roots[0]; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("scanned roots = %v, want %v", got, want)
	}
}

func TestArgumentsAreCollectedByPromptThenPassedInOrder(t *testing.T) {
	w := newWorld(fixtureScripts())
	id := scriptID(compactPath)
	first := run(t, w, api.Invocation{Ref: api.ActionRef{ID: id}})
	if first.Next == nil || first.Next.Subtitle != "prompt:argument1" || len(w.shell.ran) != 0 {
		t.Fatalf("first run = %+v, ran %v; want a prompt and no process", first, w.shell.ran)
	}
	if !first.Next.DismissAfterRun || first.Next.Ref.ID != id {
		t.Fatalf("prompt action = %+v, want to rerun the script and dismiss", first.Next)
	}
	w.shell.result = api.ShellResult{Stdout: "hello Ada\n"}
	form := api.FormValues{"argument1": api.TextValue("Ada"), "argument2": api.TextValue("")}
	second := run(t, w, api.Invocation{Ref: *first.Next.Ref, Form: form})
	if len(w.shell.ran) != 1 || w.shell.ran[0].command != compactPath || strings.Join(w.shell.ran[0].args, "|") != "Ada|" {
		t.Fatalf("ran %+v, want the script with its two arguments", w.shell.ran)
	}
	if second.Toast == nil || second.Toast.Message != "hello Ada" {
		t.Fatalf("result = %+v, want a toast with the last line", second)
	}
}

func TestCommandLineArgumentsSkipThePrompt(t *testing.T) {
	w := newWorld(fixtureScripts())
	w.shell.result = api.ShellResult{Stdout: "ok"}
	in := api.Invocation{Ref: api.ActionRef{ID: scriptID(compactPath)}, Launch: api.LaunchContext{Arguments: map[string]string{"argument1": "Bo"}}}
	if result := run(t, w, in); result.Next != nil || len(w.shell.ran) != 1 || w.shell.ran[0].args[0] != "Bo" {
		t.Fatalf("result %+v, ran %+v", result, w.shell.ran)
	}
}

func TestRunsGoThroughTheShellServiceInTheScriptsFolderWithATimeout(t *testing.T) {
	w := newWorld(fixtureScripts())
	run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(silentPath)}})
	run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(fullPath)}})
	quiet, full := w.shell.ran[0], w.shell.ran[1]
	if quiet.options.CWD != "/s" || quiet.options.TimeoutMs != quickTimeoutMs || full.options.TimeoutMs != fullTimeoutMs {
		t.Fatalf("options = %+v and %+v", quiet.options, full.options)
	}
}

func TestFullOutputOpensAPreviewOfTheOutput(t *testing.T) {
	w := newWorld(fixtureScripts())
	w.shell.result = api.ShellResult{Stdout: "line one\n```\nline two\n"}
	result := run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(fullPath)}})
	if result.View == nil || result.View.Kind != api.ViewPreview || result.Toast != nil {
		t.Fatalf("result = %+v, want a preview", result)
	}
	markdown := result.View.Preview.Markdown
	if !strings.HasPrefix(markdown, "````\n") || !strings.Contains(markdown, "line two") {
		t.Fatalf("markdown = %q, want the output inside a fence longer than any in it", markdown)
	}
	if err := result.View.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSilentShowsNothingAndCompactShowsTheLastLine(t *testing.T) {
	w := newWorld(fixtureScripts())
	w.shell.result = api.ShellResult{Stdout: "a\nb\n\n"}
	if result := run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(silentPath)}}); result.Toast != nil || result.View != nil || result.Next != nil {
		t.Fatalf("silent result = %+v, want nothing", result)
	}
	compact := run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(compactPath)}, Form: api.FormValues{"argument1": api.TextValue("x")}})
	if compact.Toast == nil || compact.Toast.Message != "b" {
		t.Fatalf("compact result = %+v, want a toast with b", compact)
	}
}

func TestInlineStoresTheLastLineAsTheSubtitleAndRefreshesTheList(t *testing.T) {
	w := newWorld(fixtureScripts())
	w.shell.result = api.ShellResult{Stdout: "\x1b[32m12:00\x1b[0m\n"}
	run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(inlinePath)}, Launch: api.LaunchContext{Reason: "interval"}})
	if *w.invalidated != 1 {
		t.Fatalf("root invalidations = %d, want 1", *w.invalidated)
	}
	if got := commandsByTitle(t, w)["Clock"].Subtitle; got != "12:00" {
		t.Fatalf("clock subtitle = %q, want the stripped last line", got)
	}
}

func TestAFailingScriptSaysSoWhateverItsMode(t *testing.T) {
	w := newWorld(fixtureScripts())
	w.shell.result = api.ShellResult{Stderr: "boom\n", ExitCode: 2}
	silent := run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(silentPath)}})
	if silent.Toast == nil || silent.Toast.Tone != string(api.ToneDanger) || !strings.Contains(silent.Toast.Message, "boom") {
		t.Fatalf("silent failure = %+v", silent)
	}
	full := run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(fullPath)}})
	if full.View == nil || !strings.Contains(full.View.Preview.Markdown, "boom") {
		t.Fatalf("full output failure = %+v, want the output previewed", full)
	}
}

func TestAScriptThatCannotStartIsExplained(t *testing.T) {
	w := newWorld(fixtureScripts())
	w.shell.err = errors.New("fork/exec /s/quiet.sh: permission denied")
	result := run(t, w, api.Invocation{Ref: api.ActionRef{ID: scriptID(silentPath)}})
	if result.Toast == nil || !strings.Contains(result.Toast.Message, "not executable. Run chmod +x on quiet.sh") {
		t.Fatalf("result = %+v, want the chmod hint", result)
	}
}

func TestAScriptThatWasRemovedIsNotFound(t *testing.T) {
	w := newWorld(map[string]string{})
	if _, err := (Extension{}).RunAction(w, api.Invocation{Ref: api.ActionRef{ID: "script-gone"}}); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestCreateWritesAnExecutableTemplateAndOpensTheEditor(t *testing.T) {
	w := newWorld(map[string]string{DefaultDirectory + "/my-tool.sh": "taken"})
	prompt := run(t, w, api.Invocation{Ref: api.ActionRef{ID: CreateCommandID}})
	if prompt.Next == nil || prompt.Next.Ref.ID != createAction {
		t.Fatalf("prompt = %+v", prompt)
	}
	result := run(t, w, api.Invocation{Ref: api.ActionRef{ID: createAction}, Form: api.FormValues{"title": api.TextValue("My Tool!")}})
	path := DefaultDirectory + "/my-tool-2.sh"
	written, ok := w.files.writes[path]
	if !ok {
		t.Fatalf("writes = %v, want %s, the next free name", w.files.writes, path)
	}
	header, err := ParseHeader(written)
	if err != nil || header.Title != "My Tool!" || header.Mode != ModeCompact || len(header.Arguments) != 1 {
		t.Fatalf("template header = %+v, err %v", header, err)
	}
	last := w.shell.ran[len(w.shell.ran)-1]
	if last.command != "chmod" || last.args[0] != "+x" || last.args[1] != path {
		t.Fatalf("ran %+v, want chmod +x on the script", w.shell.ran)
	}
	if result.View == nil || result.View.Kind != api.ViewEditor || result.View.Editor.Content != written || result.View.Editor.Submit.Ref.Args[pathArg] != path {
		t.Fatalf("view = %+v, want the editor over the new script", result.View)
	}
	saved := run(t, w, api.Invocation{Ref: *result.View.Editor.Submit.Ref, EditorContent: "edited"})
	if w.files.files[path] != "edited" || saved.Toast == nil {
		t.Fatalf("save left %q and %+v", w.files.files[path], saved)
	}
}

func TestAddFolderListsItOnceInTheSetting(t *testing.T) {
	w := newWorld(nil)
	form := api.FormValues{"folder": api.TextValue("/work/scripts")}
	run(t, w, api.Invocation{Ref: api.ActionRef{ID: addDirAction}, Form: form})
	run(t, w, api.Invocation{Ref: api.ActionRef{ID: addDirAction}, Form: api.FormValues{"folder": api.TextValue("/other")}})
	again := run(t, w, api.Invocation{Ref: api.ActionRef{ID: addDirAction}, Form: form})
	if got := w.settings.values[DirectoriesSettingID]; got != "/work/scripts,/other" || again.Toast.Message != "Already scanned" {
		t.Fatalf("setting = %q, toast %+v", got, again.Toast)
	}
}

func TestFilesChangedJobInvalidatesTheCommandList(t *testing.T) {
	w := newWorld(fixtureScripts())
	run(t, w, api.Invocation{Ref: api.ActionRef{ID: changedCommandID}, Launch: api.LaunchContext{Event: "files.changed"}})
	if *w.invalidated != 1 {
		t.Fatalf("invalidations = %d, want 1", *w.invalidated)
	}
}

func TestManifestValidates(t *testing.T) {
	if err := New().Manifest().ValidateBuiltIn(); err != nil {
		t.Fatal(err)
	}
}
