package apps

import (
	"context"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// toggleFrontmostTimeout bounds the question of which app is in front, so a slow window system cannot delay a shortcut.
const toggleFrontmostTimeout = 300 * time.Millisecond

// CanHideFrontmost reports whether the system can tell the app in front and put an app away. Where it cannot (Linux
// today: Wayland compositors offer clients no portable way to ask), a shortcut that targets an app only shows it.
func (s *Services) CanHideFrontmost() bool {
	caps := s.ports.Capabilities
	return s.ports.Windows != nil && caps.Supported(platform.CapabilityFrontmostApp) && caps.Supported(platform.CapabilityAppHide)
}

// ShowOrHide is the intent behind an app's global shortcut: put the app away when it is already in front, and bring it
// forward, launching it when needed, otherwise.
func (s *Services) ShowOrHide(app App) error {
	if s.isFrontmost(app) {
		return s.HideApp(app)
	}
	return s.ports.Shell.LaunchApp(platform.App{Name: app.Name, ID: app.ID, Path: app.Path})
}

// isFrontmost reports whether app is the one in front. A question that cannot be answered counts as no, so the
// shortcut shows the app.
func (s *Services) isFrontmost(app App) bool {
	if !s.CanHideFrontmost() || app.ID == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), toggleFrontmostTimeout)
	defer cancel()
	front, found, err := s.ports.Windows.Frontmost(ctx)
	return err == nil && found && strings.EqualFold(front.BundleID, app.ID)
}
