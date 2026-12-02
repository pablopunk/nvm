package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// An extension cannot reach the palette, whatever it declares and from wherever it calls: the service is the built-in
// AI's, behind its gate.
func TestExtensionsCannotSearchOrOpenPaletteItems(t *testing.T) {
	everything := New(Deps{}, manifestFor("acme.everything", api.KnownCapabilities()...))
	calls := []struct {
		op   string
		args any
	}{
		{protocol.OpSearch, protocol.QueryArgs{Query: "clipboard"}},
		{protocol.OpOpen, protocol.PaletteOpenArgs{Ref: "palette-item-00"}},
		{protocol.OpOpenWithPrompt, protocol.PaletteOpenArgs{Ref: "palette-item-00", Prompt: "a timer"}},
	}
	for _, method := range []string{protocol.MethodRun, protocol.MethodSearch} {
		for _, call := range calls {
			raw, _ := json.Marshal(call.args)
			ctx := protocol.WithRequestMethod(context.Background(), method)
			reply := everything.Serve(ctx, protocol.ServiceCall{CallID: 1, Service: protocol.ServicePalette, Op: call.op, Args: raw})
			requireCode(t, reply, api.CodeUnavailable, "host-only")
		}
	}
}
