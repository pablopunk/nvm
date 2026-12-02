package real

import (
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func newSelectionSources(platform.Helper) platform.SelectionSources {
	return macSelectionSources{binary: macosHelperPath(), ownPID: os.Getpid(), start: startHoldProcess}
}
