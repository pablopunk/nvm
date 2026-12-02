//go:build !darwin

package real

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// unsupportedSelectionSources answers that this OS cannot hold the text field a summon opened over; the targeted
// selection read capability is omitted here too.
type unsupportedSelectionSources struct{}

func newSelectionSources(platform.Helper) platform.SelectionSources {
	return unsupportedSelectionSources{}
}

func (unsupportedSelectionSources) HoldFocused(context.Context, platform.WindowApp) (platform.HeldSelection, error) {
	return nil, platform.ErrUnsupported
}
