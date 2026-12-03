package apps

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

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

// appTarget names app for the process port: its path, and for a Linux desktop entry its desktop file ID. A macOS bundle
// needs no ID: its instances are found by the bundle.
func (s *Services) appTarget(app App) platform.AppTarget {
	target := platform.AppTarget{Path: app.Path}
	if s.platform == "linux" {
		target.DesktopID = DesktopFileID(app.Path)
	}
	return target
}

// DesktopFileID is the desktop file ID of the entry at entryPath: its path below an "applications" folder, with each
// "/" written "-" and without ".desktop", as the freedesktop specification names it. It is "" for any other path.
func DesktopFileID(entryPath string) string {
	if path.Ext(entryPath) != ".desktop" {
		return ""
	}
	const folder = "/applications/"
	at := strings.LastIndex(entryPath, folder)
	if at < 0 {
		return ""
	}
	relative := strings.TrimSuffix(entryPath[at+len(folder):], ".desktop")
	return strings.ReplaceAll(relative, "/", "-")
}
