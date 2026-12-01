//go:build !linux && !darwin

package real

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// unsupportedSelectionSources answers that this OS cannot name the source of a selection; the selection capability is
// omitted here too.
type unsupportedSelectionSources struct{}

func newSelectionSources(platform.Helper) platform.SelectionSources {
	return unsupportedSelectionSources{}
}

func (unsupportedSelectionSources) Identify(context.Context, platform.FocusTarget) (platform.SelectionSource, error) {
	return platform.SelectionSource{}, platform.ErrUnsupported
}

func (unsupportedSelectionSources) Current(context.Context) (platform.SelectionSource, error) {
	return platform.SelectionSource{}, platform.ErrUnsupported
}

func accessibleReplace(context.Context, platform.Helper, string) (bool, error) {
	return false, platform.ErrUnsupported
}
