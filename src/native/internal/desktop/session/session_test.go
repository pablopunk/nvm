package session

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/desktop"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func hostWithEnv(t *testing.T, env map[string]string) desktop.Host {
	dir := t.TempDir()
	return desktop.Host{Getenv: func(k string) string { return env[k] }, Home: dir, DataDir: dir, Now: time.Now}
}

func TestAnUnknownSessionGetsAnIntegrationThatChangesNothing(t *testing.T) {
	integration := Current(hostWithEnv(t, map[string]string{"XDG_CURRENT_DESKTOP": "GNOME", "WAYLAND_DISPLAY": "wayland-0"}))
	system := fake.NewHotkeys()
	if integration.Active() || len(integration.Commands()) != 0 || integration.Hotkeys(system, nil) != system {
		t.Fatalf("%T is not inert", integration)
	}
}

func TestAHyprlandSessionGetsItsAdapter(t *testing.T) {
	integration := Current(hostWithEnv(t, map[string]string{"HYPRLAND_INSTANCE_SIGNATURE": "sig"}))
	if !integration.Active() || integration.Name() != "Hyprland" || len(integration.Commands()) != 1 {
		t.Fatalf("got %T %q", integration, integration.Name())
	}
}
