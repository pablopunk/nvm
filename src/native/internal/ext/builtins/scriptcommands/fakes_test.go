package scriptcommands

import (
	"context"
	"errors"
	"strings"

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
	if err := requireUserPath(path); err != nil {
		return "", err
	}
	text, ok := f.files[path]
	if !ok {
		return "", api.ErrNotFound
	}
	return text, nil
}

// requireUserPath refuses a relative path, as the host's files service does.
func requireUserPath(path string) error {
	if !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "~/") {
		return api.ErrInvalidInput
	}
	return nil
}

func (f *fakeFiles) WriteText(path, text string, overwrite bool) (api.FileRef, error) {
	if err := requireUserPath(path); err != nil {
		return api.FileRef{}, err
	}
	if _, exists := f.files[path]; exists && !overwrite {
		return api.FileRef{}, errors.New("exists")
	}
	f.files[path] = text
	f.writes[path] = text
	return api.FileRef{Path: path, Name: path}, nil
}

func (f *fakeFiles) Metadata(path string) (api.FileRef, error) {
	if err := requireUserPath(path); err != nil {
		return api.FileRef{}, err
	}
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
