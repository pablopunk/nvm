package manager

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
)

// WidgetExtensions lists the ids of the enabled extensions whose running child shows root widgets, in the manager's
// order, and those whose source declares Widgets but no longer loads, so the strip can say they need updating. An
// extension that is starting or stopped is left out until its next listing, so the strip never waits on it.
func (m *Manager) WidgetExtensions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var listed []string
	for _, key := range m.sortedKeysLocked() {
		e := m.entries[key]
		if e.runtime == nil || !m.isRunnable(e) {
			continue
		}
		if status, provides := e.runtime.Offers(protocol.MethodWidgets); provides || brokenWidgets(e, status) {
			listed = append(listed, e.bundle.Manifest.ID)
		}
	}
	return listed
}

// Widgets asks extension id to render its root widgets, within the Widgets budget. Cards that do not validate, and a
// source that declares Widgets but no longer loads, are an invalid-input failure that names what to fix: the strip
// asks for the extension to be updated. Any other failure is the caller's to ride out with what it showed before.
func (m *Manager) Widgets(ctx context.Context, id string) ([]api.Widget, *api.Failure, error) {
	return m.renderWidgets(ctx, id, false)
}

// WidgetsAfterStartup waits for the selected runtime to finish starting before a builder self-check.
// The caller's deadline covers both startup and the single render.
func (m *Manager) WidgetsAfterStartup(ctx context.Context, id string) ([]api.Widget, *api.Failure, error) {
	return m.renderWidgets(ctx, id, true)
}

func (m *Manager) renderWidgets(ctx context.Context, id string, waitForStartup bool) ([]api.Widget, *api.Failure, error) {
	var declaresWidgets bool
	runtime, err := m.admittedRuntimeFor(id, func(e *entry) error {
		declaresWidgets = e.drawsWidgets
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if waitForStartup {
		if err := runtime.WaitFor(ctx, func(status supervisor.Status) bool {
			return status.State != supervisor.StateStarting
		}); err != nil {
			return nil, nil, err
		}
	}
	if declaresWidgets && runtime.Status().State == supervisor.StateBroken {
		return nil, &api.Failure{Code: api.CodeInvalid, Message: "the source does not load; check the Widgets signature and package initialization"}, nil
	}
	var widgets []api.Widget
	failure, err := m.callRuntime(ctx, runtime, id, protocol.MethodWidgets, nil, &widgets)
	if failure != nil || err != nil {
		// Only the host's refusal asks for an update; an extension's own invalid-input failure is a failed render.
		if failure != nil && failure.Code == api.CodeInvalid {
			failure = &api.Failure{Code: api.CodeInternal, Message: failure.Message, Reference: failure.Reference}
		}
		return nil, failure, err
	}
	if invalid := api.ValidateWidgets(widgets); invalid != nil {
		return nil, &api.Failure{Code: api.CodeInvalid, Message: invalid.Error()}, nil
	}
	return widgets, nil, nil
}

func brokenWidgets(e *entry, status supervisor.Status) bool {
	return e.drawsWidgets && status.State == supervisor.StateBroken
}
