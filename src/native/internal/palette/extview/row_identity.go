package extview

// currentInstallationIdentity is the identity of the extension's running installation, which an action that reads a
// picture carries so the host can refuse it once that installation is replaced. While rows are being built it is read
// once for the whole pass: asking the manager per row took its lock once per tile, and each wait stalled the UI
// thread behind the picture loads that hold it.
func (s *Session) currentInstallationIdentity() any {
	if s.rowIdentityKnown {
		return s.rowIdentity
	}
	if s.deps.CommandSnapshotIdentity == nil {
		return nil
	}
	return s.deps.CommandSnapshotIdentity(s.extID)
}

// readInstallationIdentityOnceForRows makes currentInstallationIdentity answer from one read until the returned
// function ends the pass. A pass nested in another keeps the outer read.
func (s *Session) readInstallationIdentityOnceForRows() (endPass func()) {
	if s.rowIdentityKnown || s.deps.CommandSnapshotIdentity == nil {
		return func() {}
	}
	s.rowIdentity, s.rowIdentityKnown = s.deps.CommandSnapshotIdentity(s.extID), true
	return s.forgetRowsInstallationIdentity
}

func (s *Session) forgetRowsInstallationIdentity() {
	s.rowIdentity, s.rowIdentityKnown = nil, false
}

// installationOf is the installation that drew the view, for a request to its own extension. A request to another
// extension, such as the AI chat built-in, names none.
func (s *Session) installationOf(extID string) any {
	if extID != s.extID {
		return nil
	}
	return s.installationIdentity
}
