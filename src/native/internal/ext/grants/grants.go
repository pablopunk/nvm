// Package grants reads capability declarations the way the host enforces them. The broad system declaration is an
// alias for the intents it stood for before the split, so a manifest that declares it keeps every operation it had.
//
// Layer: ext. The package imports api only.
package grants

import "github.com/pablopunk/nvm/native/internal/ext/api"

var systemAliasIntents = []api.Capability{api.CapabilityShell, api.CapabilityNotify, api.CapabilityAppsControl}

// Of returns what declaring capability grants: itself, and for system also the intents it stands for.
func Of(capability api.Capability) []api.Capability {
	if capability == api.CapabilitySystem {
		return append([]api.Capability{capability}, systemAliasIntents...)
	}
	return []api.Capability{capability}
}

// Granted returns every capability a declared list grants. The runtime gate, the source check and saved enablement
// reviews all read declarations through it.
func Granted(declared []api.Capability) map[api.Capability]bool {
	granted := map[api.Capability]bool{}
	for _, capability := range declared {
		for _, grant := range Of(capability) {
			granted[grant] = true
		}
	}
	return granted
}
