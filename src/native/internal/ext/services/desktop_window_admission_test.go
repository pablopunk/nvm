package services

import (
	"context"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// A window move or focus change admitted after its call or its handler ended never reaches the window engine.
func TestWindowEffectsStopAtTheDesktopAdmission(t *testing.T) {
	layout := api.WindowLayout{Kind: api.LayoutCenter}
	calls := map[string]any{
		protocol.OpFocus:         protocol.FocusArgs{Handle: "w1"},
		protocol.OpApplyTo:       protocol.ApplyToArgs{Handle: "w1", Layout: layout},
		protocol.OpApply:         protocol.ApplyArgs{Layout: layout},
		protocol.OpFocusNeighbor: protocol.FocusNeighborArgs{Direction: "right"},
	}
	for op, args := range calls {
		for _, closed := range []bool{false, true} {
			t.Run(op+map[bool]string{false: "-cancelled", true: "-closed"}[closed], func(t *testing.T) {
				host, deps := newDesktopHost(t, platform.CapabilityWindowManagement)
				h := desktopHandler(t, deps, api.CapabilityWindowManagement)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				expected := error(context.Canceled)
				if closed {
					_ = h.Close()
					expected = api.ErrNotAvailable
				} else {
					cancel()
				}
				_, err := h.serveDesktopWindows(ctx, protocol.ServiceCall{Op: op, Args: mustRaw(t, args)})
				if !errors.Is(err, expected) {
					t.Fatalf("admission error: %v", err)
				}
				if len(host.windows.focused)+len(host.windows.placed)+len(host.windows.applied)+len(host.windows.neighbors) != 0 {
					t.Fatal("a refused call reached the window engine")
				}
			})
		}
	}
}
