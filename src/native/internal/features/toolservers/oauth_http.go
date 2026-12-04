package toolservers

import (
	"context"
	"net/url"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// signInEndpoints reaches the sign-in service of a server of one address class, through the tool server port: each
// request is bound to exactly its own URL, never redirected, and refused on a network the server is not on.
type signInEndpoints struct {
	port  platform.ToolServerHTTP
	class platform.AddressClass
}

func (h *Host) signInEndpoints(serverClass platform.AddressClass) signInEndpoints {
	return signInEndpoints{port: h.deps.HTTP, class: serverClass}
}

// post sends one form to endpoint.
func (e signInEndpoints) post(ctx context.Context, endpoint string, form url.Values, basic *platform.BasicAuth) (platform.FormAnswer, error) {
	return platform.PostSignInForm(ctx, platform.ToolServerSignInClient(e.port, e.class), endpoint, form, basic)
}
