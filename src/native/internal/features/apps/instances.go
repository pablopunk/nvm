package apps

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Instance is one live process of an app, as the user is shown it before a force quit.
type Instance = platform.AppProcess

// AppInstances returns the live processes of app that carry a full identity: on macOS the running instances of its
// bundle, and on Linux the processes that run the program its desktop entry launches.
func (s *Services) AppInstances(app App) ([]Instance, error) {
	if s.ports.AppProcesses == nil {
		return nil, platform.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), lifecycleScriptTimeout)
	defer cancel()
	found, err := s.ports.AppProcesses.Instances(ctx, s.appTarget(app))
	if err != nil {
		return nil, err
	}
	var out []Instance
	for _, instance := range found {
		if instance.Complete() {
			out = append(out, instance)
		}
	}
	return out, nil
}

// ForceQuitInstances ends exactly the given processes, each through the system's handle on that process. One that
// ended or is no longer the same process is left alone.
func (s *Services) ForceQuitInstances(instances []Instance) (QuitOutcome, error) {
	out := QuitOutcome{Found: len(instances)}
	if s.ports.AppProcesses == nil {
		return out, platform.ErrUnsupported
	}
	for _, instance := range instances {
		ctx, cancel := context.WithTimeout(context.Background(), lifecycleScriptTimeout)
		err := s.ports.AppProcesses.ForceQuit(ctx, instance)
		cancel()
		switch {
		case err == nil:
			out.Killed++
		case errors.Is(err, platform.ErrUnsupported):
			return out, err
		case !errors.Is(err, platform.ErrNotFound):
			out.Failed++
		}
	}
	if out.Failed > 0 {
		return out, fmt.Errorf("could not force quit %d of %d processes", out.Failed, len(instances))
	}
	return out, nil
}

// appTarget names app for the process port: its path, and on Linux the program and arguments its desktop entry's Exec
// line launches. A macOS bundle needs neither: its instances are found by the bundle.
func (s *Services) appTarget(app App) platform.AppTarget {
	target := platform.AppTarget{Path: app.Path}
	if s.platform != "linux" || s.ports.FS == nil || path.Ext(app.Path) != ".desktop" {
		return target
	}
	data, err := s.ports.FS.ReadFile(app.Path)
	if err != nil {
		return target
	}
	entry, ok := ParseDesktopEntry(string(data))
	if !ok {
		return target
	}
	if program, arguments := LaunchedCommand(entry.Command); program != "" {
		target.Programs, target.Arguments = []string{program}, arguments
	}
	return target
}
