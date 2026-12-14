package app

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/enablement"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/store"
)

// evalRenderScale draws the eval's pictures at a Retina scale, as the judge compares them with what the user sees.
const evalRenderScale = 2

// TestRenderEvalExtensions draws every extension the builder eval (cmd/aieval -builder) wrote, as the palette shows it:
// each command's view, its answer to the case's query, and its widgets in the root's strip. The pictures go next to
// each extension for the eval's judge. It runs only when NVM_EVAL_RENDER_DIR names the eval's output folder.
func TestRenderEvalExtensions(t *testing.T) {
	root := os.Getenv("NVM_EVAL_RENDER_DIR")
	if root == "" {
		t.Skip("NVM_EVAL_RENDER_DIR is not set")
	}
	dirs, _ := filepath.Glob(filepath.Join(root, "*", "*", "extension"))
	for _, dir := range dirs {
		caseDir := filepath.Dir(dir)
		if _, err := os.Stat(filepath.Join(caseDir, "render.json")); err == nil {
			continue
		}
		rel, _ := filepath.Rel(root, caseDir)
		t.Run(rel, func(t *testing.T) { renderEvalExtension(t, dir, caseDir) })
	}
}

// evalRender is what drawing one extension produced: the pictures and the views or renders that failed.
type evalRender struct {
	Pictures []string `json:"pictures"`
	Problems []string `json:"problems,omitempty"`
}

func renderEvalExtension(t *testing.T, dir, caseDir string) {
	report := evalRender{}
	defer func() {
		data, _ := json.MarshalIndent(report, "", "  ")
		_ = os.WriteFile(filepath.Join(caseDir, "render.json"), data, 0o644)
	}()
	files, id, err := readEvalExtension(dir)
	if err != nil {
		report.Problems = append(report.Problems, err.Error())
		return
	}
	m := evalManager(t)
	if err := m.Install(id, files, true); err != nil {
		report.Problems = append(report.Problems, "install: "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := m.WaitFor(ctx, id, func(s supervisor.Status) bool { return s.State == supervisor.StateRunning }); err != nil {
		report.Problems = append(report.Problems, "start: "+err.Error())
		return
	}
	p := goldenPalette(t)
	p.exts.mgr.Store(m)
	draw := func(name string) {
		path := filepath.Join(caseDir, name+".png")
		if err := writeEvalPicture(p.View, path); err != nil {
			report.Problems = append(report.Problems, name+": "+err.Error())
			return
		}
		report.Pictures = append(report.Pictures, name+".png")
	}
	if hasEvalWidgets(m, id) {
		host := p.widgetHost()
		host.OnShown()
		waitForEvalWidgets(host.Extensions)
		goldenOpen(p, p.rootView())
		p.SetStack(p.rootView())
		goldenQuery(p, "")
		draw("widgets")
	}
	if query := evalQuery(caseDir); query != "" {
		p.SetStack(p.rootView())
		goldenQuery(p, query)
		time.Sleep(300 * time.Millisecond)
		draw("search")
	}
	for _, declared := range m.Commands(context.Background()) {
		if declared.ExtensionID != id {
			continue
		}
		for i, command := range declared.Commands {
			if command.Mode != "" && command.Mode != api.ModeView || i >= 3 {
				continue
			}
			result, failure, err := m.Run(context.Background(), id, api.Invocation{Ref: api.ActionRef{ID: command.ID}})
			switch {
			case err != nil:
				report.Problems = append(report.Problems, command.ID+": "+err.Error())
			case failure != nil:
				report.Problems = append(report.Problems, command.ID+": "+string(failure.Code)+": "+failure.Message)
			case result.View != nil:
				session := extview.NewSession(syncViewDeps(m), id, *result.View)
				showView(t, p, session)
				time.Sleep(300 * time.Millisecond)
				draw("command-" + safeEvalName(command.ID))
			}
		}
	}
}

// evalManager is an extension manager over the real file system, network, shell and commands, so the extension shows
// the data it would show the user, with a clipboard of its own.
func evalManager(t *testing.T) *manager.Manager {
	t.Helper()
	dir := t.TempDir()
	ports := real.NewPorts()
	state, err := store.Open(ports.FS, ports.Clock, filepath.Join(dir, "state"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = state.Close() })
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}
	m, err := manager.New(manager.Ports{
		Files: ports.FS, Clock: ports.Clock, Worker: real.NewWorker(), Processes: ports.Processes,
		Network: ports.PublicHTTP, Clipboard: fake.NewClipboard(), Shell: ports.Shell, Commands: ports.Commands,
		Capabilities: ports.Capabilities, OS: runtime.GOOS,
	}, filepath.Join(dir, "extensions"), enablement.Open(state), manager.Options{
		Executable: exe,
		DataRoot:   filepath.Join(dir, "extension-data"),
		Home:       filepath.Join(dir, "home"),
	})
	if err != nil {
		t.Fatalf("manager.New: %v", err)
	}
	t.Cleanup(m.Close)
	return m
}

func readEvalExtension(dir string) (map[string][]byte, string, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		data, err := os.ReadFile(path)
		files[filepath.ToSlash(rel)] = data
		return err
	})
	if err != nil {
		return nil, "", err
	}
	var manifest struct {
		ID string `json:"id"`
	}
	for _, name := range []string{"extension.json", "manifest.json"} {
		if data, ok := files[name]; ok {
			_ = json.Unmarshal(data, &manifest)
		}
	}
	return files, manifest.ID, nil
}

func hasEvalWidgets(m *manager.Manager, id string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	widgets, _, err := m.Widgets(ctx, id)
	return err == nil && len(widgets) > 0
}

// waitForEvalWidgets waits until the strip lists an extension, at most a few seconds.
func waitForEvalWidgets(extensions func() []string) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && len(extensions()) == 0 {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)
}

// evalQuery is the case's palette query, from the result the eval wrote next to the extension.
func evalQuery(caseDir string) string {
	var result struct {
		Runtime struct {
			Search struct {
				Query string `json:"query"`
			} `json:"search"`
		} `json:"runtime"`
	}
	data, _ := os.ReadFile(filepath.Join(caseDir, "result.json"))
	_ = json.Unmarshal(data, &result)
	return result.Runtime.Search.Query
}

func writeEvalPicture(view func(), path string) error {
	tt := ui.NewTesterWith(view, width, height, ui.TesterOptions{})
	tt.SetScale(evalRenderScale)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, tt.Image())
}

func safeEvalName(id string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == ' ' || r == ':' {
			return '-'
		}
		return r
	}, id)
}
