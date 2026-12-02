//go:build !linux && !darwin

package real

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// copyGesture reports that the copy gesture is unavailable on this OS; the capability is omitted there.
func copyGesture(context.Context, platform.Helper, string) error {
	return platform.ErrUnsupported
}

// accessibleSelection reports that no accessibility read exists on this OS.
func accessibleSelection(context.Context, platform.Helper) (string, error) {
	return "", platform.ErrUnsupported
}

// guardedAccessibleSelection reports that this OS has no guarded selection read: nothing checks the focused field.
func guardedAccessibleSelection(context.Context, platform.Helper, platform.SelectionTarget) (string, error) {
	return "", platform.ErrUnsupported
}

// guardedCopyGesture reports that this OS has no guarded copy: nothing checks that the focused field is not a password.
func guardedCopyGesture(context.Context, platform.Helper, platform.SelectionTarget) error {
	return platform.ErrUnsupported
}
