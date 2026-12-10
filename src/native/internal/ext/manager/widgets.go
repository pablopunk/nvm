package manager

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// WidgetExtensions lists the ids of the enabled extensions whose running child shows root widgets, in the manager's
// order. An extension that is starting or stopped is left out until its next listing, so the strip never waits on it.
func (m *Manager) WidgetExtensions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var listed []string
	for _, key := range m.sortedKeysLocked() {
		e := m.entries[key]
		if e.runtime != nil && m.isRunnable(e) && e.runtime.Provides(protocol.MethodWidgets) {
			listed = append(listed, e.bundle.Manifest.ID)
		}
	}
	return listed
}

// Widgets asks extension id to render its root widgets, within the Widgets budget. Cards that do not validate are a
// failure, so the caller keeps what it showed before.
func (m *Manager) Widgets(ctx context.Context, id string) ([]api.Widget, *api.Failure, error) {
	var widgets []api.Widget
	failure, err := m.callProvider(ctx, id, protocol.MethodWidgets, nil, &widgets)
	if failure != nil || err != nil {
		return nil, failure, err
	}
	if invalid := api.ValidateWidgets(widgets); invalid != nil {
		return nil, &api.Failure{Code: api.CodeInvalid, Message: invalid.Error()}, nil
	}
	return widgets, nil, nil
}
