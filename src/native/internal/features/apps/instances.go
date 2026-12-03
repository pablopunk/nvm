package apps

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Instance is one running instance of an app, as the user is shown it before a force quit.
type Instance = platform.AppProcess

// runningInstances is the one snapshot force quit reads: every running instance the system can attribute to an app,
// Nevermind left out.
func (s *Services) runningInstances() ([]Instance, error) {
	if s.ports.AppProcesses == nil {
		return nil, platform.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), lifecycleScriptTimeout)
	defer cancel()
	found, err := s.ports.AppProcesses.Running(ctx)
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

// AppInstances returns the running instances of app from the snapshot.
func (s *Services) AppInstances(app App) ([]Instance, error) {
	running, err := s.runningInstances()
	if err != nil {
		return nil, err
	}
	var out []Instance
	for _, instance := range running {
		if sameAppPath(instance.AppPath, app.Path) {
			out = append(out, instance)
		}
	}
	return out, nil
}

// ForceQuittableApps returns the apps of list that have a running instance in the snapshot, in list order. Nevermind is
// never among them, and a system that cannot attribute processes to apps has none.
func (s *Services) ForceQuittableApps(list []App) ([]App, error) {
	running, err := s.runningInstances()
	if errors.Is(err, platform.ErrUnsupported) {
		return []App{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []App{}
	for _, app := range list {
		for _, instance := range running {
			if sameAppPath(instance.AppPath, app.Path) {
				out = append(out, app)
				break
			}
		}
	}
	return out, nil
}

// ForceQuitInstances ends exactly the given instances, each through the system's handle on it. One that ended or is no
// longer the same instance is left alone.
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

// sameAppPath reports whether two app paths name the same bundle on disk, by its file identity: a symlinked app such as
// Safari matches its target, and on a case-sensitive volume Editor.app never matches editor.app.
func sameAppPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}
