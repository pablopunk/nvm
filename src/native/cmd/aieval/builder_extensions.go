package main

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ai/builder"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/install"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
)

// managerExtensions is a real extension manager as the builder uses it, the same mapping the app makes: checks run in
// a child process of this binary and installs land in the harness's own extensions folder.
type managerExtensions struct {
	m *manager.Manager
}

var _ builder.Extensions = managerExtensions{}

func (e managerExtensions) Definition(id string) (api.Manifest, string, error) {
	return e.m.Definition(id)
}

func (e managerExtensions) Check(id string, files map[string][]byte) ([]string, error) {
	return e.m.Check(id, files)
}

func (e managerExtensions) EditSnapshot(id string) (map[string][]byte, any, error) {
	files, revision, err := e.m.EditSnapshot(id)
	if errors.Is(err, install.ErrUnreplaceableSource) {
		return nil, nil, builder.ErrReferenceOnly
	}
	return files, revision, err
}

func (e managerExtensions) InstallEdit(ctx context.Context, id string, files map[string][]byte, enable bool, revision any) (bool, error) {
	token, ok := revision.(*manager.EditRevision)
	if !ok || token == nil {
		return false, errors.New("invalid edit revision")
	}
	return e.m.InstallEdit(ctx, id, files, enable, token)
}

func (e managerExtensions) Catalog() []builder.Installed {
	entries := e.m.Catalog()
	installed := make([]builder.Installed, 0, len(entries))
	for _, entry := range entries {
		installed = append(installed, builder.Installed{ID: entry.ID, Title: entry.Title, Enabled: entry.Enabled, Titles: entry.Titles, Capabilities: entry.Capabilities})
	}
	return installed
}

func (e managerExtensions) Widgets(ctx context.Context, id string) ([]api.Widget, *api.Failure, error) {
	return e.m.WidgetsAfterStartup(ctx, id)
}
