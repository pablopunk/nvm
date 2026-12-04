package child

import (
	"errors"
	"path/filepath"

	"github.com/pablopunk/nvm/native/internal/ext/bundle"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

// errSourceChanged refuses a folder that no longer hashes to the revision the host scanned.
var errSourceChanged = errors.New(protocol.SourceChangedMessage)

// loadScannedSource reads the extension folder that holds path once, checks that it still hashes to revision, and
// returns the source made from those same bytes, so the code that runs is exactly the code the host scanned and bound
// its grants to. An empty revision loads the folder as it is.
func loadScannedSource(path, revision string) (string, error) {
	if revision == "" {
		return loadSource(path)
	}
	scanned := bundle.Load(real.NewPorts().FS, filepath.Dir(path))
	if !scanned.Runnable() || scanned.Hash != revision {
		return "", errSourceChanged
	}
	if len(scanned.Sources) <= 1 {
		return string(scanned.Source), nil
	}
	return mergeSources(scanned.Sources)
}
