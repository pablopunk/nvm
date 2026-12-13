package aichats

import (
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestPortRaycastRowsStartABuilderChat(t *testing.T) {
	ctx := contextWith()
	result, err := Extension{}.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: opRaycastRows}, Value: "brew"})
	if err != nil || result.Patch == nil || len(result.Patch.Items) != 1 || result.Patch.Items[0].Primary == nil {
		t.Fatalf("rows = %+v, %v", result, err)
	}
	port := result.Patch.Items[0].Primary
	started, err := Extension{}.RunAction(ctx, api.Invocation{Ref: *port.Ref})
	if err != nil || started.Next == nil || !strings.Contains(started.Next.Builder.Prompt, "brew") {
		t.Fatalf("port = %+v, %v", started, err)
	}
	bad, _ := Extension{}.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: opRaycastRows}, Value: "https://example.com/x"})
	if len(bad.Patch.Items) != 1 || bad.Patch.Items[0].Primary != nil {
		t.Fatalf("a foreign URL offered a port: %+v", bad.Patch.Items)
	}
}
