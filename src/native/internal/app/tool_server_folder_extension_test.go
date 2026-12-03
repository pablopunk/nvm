package app

import (
	"context"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
)

// TestFolderExtensionCannotOpenTheCredentialPrompt: a real folder extension child (acme.toolservers) returns the
// secret-entry action on a row; the host action boundary refuses it, so no masked prompt opens.
func TestFolderExtensionCannotOpenTheCredentialPrompt(t *testing.T) {
	p := goldenPalette(t)
	surfaces := paletteSurfaces(p)
	surfaces.toolServers = goldenToolServers(t, goldenMCPServers)
	p.toolServers.once.Do(func() {})
	p.toolServers.host.Store(surfaces.toolServers.Host)
	m := newManagerWithFakes(t, surfaces, nil, nil, nil, nil, "acme.toolservers")
	p.exts.mgr.Store(m)
	result, failure, err := m.Run(context.Background(), "acme.toolservers", api.Invocation{Ref: api.ActionRef{ID: "servers"}})
	if err != nil || failure != nil || result.View == nil {
		t.Fatalf("run = %+v, %+v, %v", result, failure, err)
	}
	action := result.View.Items[3].Primary
	if action == nil || action.Kind != api.ActionToolServerCredential {
		t.Fatalf("row primary = %+v; want the fixture's secret-entry action", action)
	}
	h := &credentialHost{popped: make(chan struct{})}
	extview.ActionFor(p.extensionViewDeps(m), "acme.toolservers", *action).Run(h)
	if len(h.pushed) != 0 || len(h.toasts) != 1 || h.toasts[0] != toolServerBuiltInOnly {
		t.Fatalf("pushed %v, toasts %v; want the folder extension refused", h.pushed, h.toasts)
	}
}
