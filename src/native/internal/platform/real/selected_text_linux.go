package real

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// copyGesture sends Ctrl+C to the focused X11 window with xdotool, after the same focus check the paste gesture makes.
func copyGesture(ctx context.Context, helper platform.Helper, expectedAppID string) error {
	return keyGesture(ctx, helper, expectedAppID, "ctrl+c")
}

// accessibleSelection reports that no accessibility read exists on Linux; the copy gesture is the only way.
func accessibleSelection(context.Context, platform.Helper) (string, error) {
	return "", platform.ErrUnsupported
}

// guardedAccessibleSelection reports that Linux has no guarded selection read: nothing checks the focused field.
func guardedAccessibleSelection(context.Context, platform.Helper, platform.SelectionTarget) (string, error) {
	return "", platform.ErrUnsupported
}

// guardedCopyGesture reports that Linux has no guarded copy: nothing checks that the focused field is not a password.
func guardedCopyGesture(context.Context, platform.Helper, platform.SelectionTarget) error {
	return platform.ErrUnsupported
}
