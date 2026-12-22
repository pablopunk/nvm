package real

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// focusedAppQuery asks one compositor for the focused window's app ID. present says whether that compositor runs this
// session and can answer.
type focusedAppQuery struct {
	present func() bool
	ask     func(ctx context.Context, helper platform.Helper) (string, error)
}

// focusedAppQueries lists the compositors that can answer, each in its own focused_app_<desktop>.go. Wayland offers
// clients no portable way to ask.
var focusedAppQueries = []focusedAppQuery{hyprlandFocusedApp}

// waylandFocusedApp names the focused window's app ID, or platform.ErrUnsupported when this compositor cannot say.
func waylandFocusedApp(ctx context.Context, helper platform.Helper) (string, error) {
	for _, query := range focusedAppQueries {
		if query.present() {
			return query.ask(ctx, helper)
		}
	}
	return "", platform.ErrUnsupported
}
