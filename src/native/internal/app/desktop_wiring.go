package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/pablopunk/nvm/native/internal/desktop"
	"github.com/pablopunk/nvm/native/internal/desktop/session"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/instance"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// desktopSession is the integration with the desktop the app runs in, picked on first use. An unknown desktop gets one
// that does nothing, so callers never ask which desktop it is.
func (p *App) desktopSession() desktop.Integration {
	if p.desktop == nil {
		home, _ := os.UserHomeDir()
		p.desktop = session.Current(desktop.Host{
			Getenv: os.Getenv, Home: home, DataDir: dataDir(), Run: p.runDesktopTool, Now: time.Now,
		})
	}
	return p.desktop
}

// runDesktopTool runs a desktop's own program through the commands port, with the user's login PATH.
func (p *App) runDesktopTool(ctx context.Context, name string, args ...string) ([]byte, int, error) {
	if p.ports.Commands == nil {
		return nil, 0, platform.ErrUnsupported
	}
	result, err := p.ports.Commands.Run(ctx, platform.CommandSpec{Binary: name, Args: args})
	return result.Stdout, result.ExitCode, err
}

// shortcutHotkeys is the hotkey port the shortcut manager binds through. A desktop that runs the shortcuts itself keeps
// them out of the system's port.
func (p *App) shortcutHotkeys() platform.Hotkeys {
	if p.ports.Hotkeys == nil {
		return nil
	}
	return p.desktopSession().Hotkeys(p.ports.Hotkeys, p.requestDesktopSync)
}

// requestDesktopSync tells the desktop about the shortcuts after they change, once for a burst of changes.
func (p *App) requestDesktopSync() {
	if !p.desktopReady.Load() || !p.desktopSession().Active() {
		return
	}
	p.desktopSync.request(p.onUI, p.syncDesktop)
}

// syncDesktop keeps the desktop in line with the shortcuts without being asked. It waits for the extensions so no
// extension shortcut is judged before it exists, and it runs on the UI thread. One sync runs at a time: a request made
// meanwhile runs once more afterwards, from the shortcuts as they are then, so the last request always wins. Success is
// silent; a problem is reported once (see finishDesktopSync).
func (p *App) syncDesktop() {
	if p.extensionManager() == nil {
		return
	}
	run := &p.desktopSync
	if run.running {
		run.again = true
		return
	}
	run.running = true
	integration, desired := p.desktopSession(), p.desktopDesired()
	safego.Go("desktop.sync", func(ctx context.Context) {
		outcome, err := integration.Sync(ctx, desired)
		p.onUI(func() {
			run.running = false
			p.finishDesktopSync(outcome, err)
			if run.again {
				run.again = false
				p.syncDesktop()
			}
		})
	})
}

// finishDesktopSync rebinds the system's shortcuts when the desktop took over, and reports a problem once.
func (p *App) finishDesktopSync(outcome desktop.Outcome, err error) {
	if outcome.OwnershipChanged {
		p.resumeShortcutBindings()
	}
	name := p.desktopSession().Name()
	if err != nil {
		logx.Default().Warn("desktop.sync.failed", logx.F{"desktop": name, "error": err.Error()})
	}
	if message := desktopProblem(outcome, err); p.desktopReported.shouldReport(message) {
		p.notifySystem(name+" shortcuts", message)
	}
}

// desktopProblem names what a sync could not do, in a short sentence, or "" when all went well.
func desktopProblem(outcome desktop.Outcome, err error) string {
	if err != nil {
		return "Not updated, your config was restored: " + err.Error()
	}
	return outcome.Problem
}

// resumeShortcutBindings binds the shortcuts again, so ownership moves between the system and the desktop.
func (p *App) resumeShortcutBindings() {
	if p.shortcutMgr != nil && !p.shortcutMgr.Suspended() {
		p.shortcutMgr.Suspend()
		p.summonChanged(p.shortcutMgr.Resume())
	}
}

// desktopDesired is what the desktop should hold for the current shortcuts. It runs on the UI thread.
func (p *App) desktopDesired() desktop.Desired {
	m := p.shortcutsManager()
	return desktop.Desired{Palette: m.PaletteAccelerator(), Actions: p.runnableActions(m.Accelerators()), Identity: desktopIdentity()}
}

// desktopIdentity is the executable bindings run, the app IDs of the app's windows (the executable's name, which MyGo
// uses as the Wayland app ID, and the installed command's name, used when a desktop entry starts it) and the layer
// namespaces of its panels (the app's name, which MyGo gives its layer surfaces, falling back to the executable's).
func desktopIdentity() desktop.Identity {
	exe, err := instance.Executable()
	if err != nil {
		return desktop.Identity{}
	}
	classes := []string{filepath.Base(exe)}
	if !slices.Contains(classes, appFolderSlug) {
		classes = append(classes, appFolderSlug)
	}
	namespaces := []string{mygo.App.Name()}
	if base := filepath.Base(exe); !slices.Contains(namespaces, base) {
		namespaces = append(namespaces, base)
	}
	return desktop.Identity{Executable: exe, Classes: classes, Namespaces: namespaces}
}
