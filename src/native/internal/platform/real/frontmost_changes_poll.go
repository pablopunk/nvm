package real

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Systems without activation events, such as X11, read the front app on a timer.
const (
	frontmostPollEvery   = 5 * time.Second
	frontmostPollTimeout = 3 * time.Second
)

// frontmostReader names the app in front, as WindowManager.Frontmost does.
type frontmostReader func(ctx context.Context) (platform.WindowApp, bool, error)

// polledFrontmostChanges reports the front app by reading it now and then every period.
type polledFrontmostChanges struct {
	read  frontmostReader
	every time.Duration
}

// pollFrontmostChangesOf reads the front app from windows, or is nil when the system has no window manager.
func pollFrontmostChangesOf(windows platform.WindowManager) platform.FrontmostChanges {
	if windows == nil {
		return nil
	}
	return polledFrontmostChanges{read: windows.Frontmost, every: frontmostPollEvery}
}

// Watch reads the front app at once and then every period until ctx ends. A failed read is skipped: the window
// system may be busy, and the next read asks again.
func (p polledFrontmostChanges) Watch(ctx context.Context, changed func(platform.WindowApp)) error {
	ticker := time.NewTicker(p.every)
	defer ticker.Stop()
	for {
		if app, found := p.readOnce(ctx); found {
			changed(app)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (p polledFrontmostChanges) readOnce(ctx context.Context) (platform.WindowApp, bool) {
	readCtx, cancel := context.WithTimeout(ctx, frontmostPollTimeout)
	defer cancel()
	app, found, err := p.read(readCtx)
	return app, found && err == nil
}
