package extview

import "github.com/pablopunk/nvm/native/internal/ext/api"

type commandOpeningSnapshot struct {
	view        api.View
	found       bool
	version     uint64
	protected   bool
	staleHashes map[[32]byte]bool
	paths       map[[32]byte]bool
	evidence    *api.SnapshotEvidence
}

// openingSnapshot returns the presentation and its protection state from one key.
func (c *CommandSnapshots) openingSnapshot(identity any, ref api.ActionRef) commandOpeningSnapshot {
	key, ok := snapshotKey(identity, ref)
	if !ok {
		return commandOpeningSnapshot{}
	}
	_, protected := c.protected[key]
	snapshot := commandOpeningSnapshot{
		protected:   protected,
		staleHashes: c.staleHashes[key],
		paths:       c.sourcePaths[key],
	}
	if entry, found := c.entries[key]; found {
		snapshot.found = true
		snapshot.version = entry.version
		snapshot.view = cloneSnapshot(entry.view)
		snapshot.evidence = snapshotPictureEvidence(snapshot.view, snapshot.paths)
	}
	return snapshot
}
