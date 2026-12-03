package manager

import "github.com/pablopunk/nvm/native/internal/ext/api"

// isEnabled reads the enabled state. A load error counts as disabled, so a damaged file never turns code on. An invalid
// manifest is off without reading the choice, since that read moves a local choice into config.json pinned to it.
func (m *Manager) isEnabled(manifest api.Manifest) bool {
	if !pinnable(manifest) {
		return false
	}
	enabled, err := m.enabled.Enabled(manifest.ID, reviewedCapabilities(manifest))
	return err == nil && enabled
}

// pinnable reports whether a folder manifest is valid enough to pin a choice to: one that fails validation never
// loads, so its declared names must not reach a saved review. Only folder extensions have a choice, so the folder
// loader's rules apply whatever the id claims: a reserved nevermind. id is refused here too.
func pinnable(manifest api.Manifest) bool {
	return manifest.Validate() == nil
}

// reviewedCapabilities is what a choice to enable is pinned to: the capabilities the manifest declares.
func reviewedCapabilities(manifest api.Manifest) []string {
	names := make([]string, len(manifest.Capabilities))
	for i, capability := range manifest.Capabilities {
		names[i] = string(capability)
	}
	return names
}
