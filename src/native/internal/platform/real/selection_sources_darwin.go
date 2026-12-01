package real

import (
	"context"
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func newSelectionSources(helper platform.Helper) platform.SelectionSources {
	return macSelectionSources{helper: helper, binary: macosHelperPath(), ownPID: os.Getpid()}
}

func accessibleReplace(ctx context.Context, helper platform.Helper, text string) (bool, error) {
	return macAccessibleReplace(ctx, helper, macosHelperPath(), text)
}
