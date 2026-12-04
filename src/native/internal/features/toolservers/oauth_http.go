package toolservers

import (
	"context"
	"net/url"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// signInEndpoints reaches one server's sign-in service under its network policy, through the tool server port: each
// request is bound to exactly its own URL, never redirected, and refused when the policy does not allow its endpoint.
type signInEndpoints struct {
	port   platform.ToolServerHTTP
	policy platform.SignInPolicy
}

// signInPolicy is the network policy of a plan's sign-in: endpoints must use https, may not be on a network the server
// is not on, and use plain http on this computer only where the host has that capability (tests and automation).
func (h *Host) signInPolicy(plan LaunchPlan) platform.SignInPolicy {
	return platform.SignInPolicy{ServerClass: plan.Target.Class, PlaintextLoopback: h.deps.PlaintextLoopbackSignIn}
}

func (h *Host) signInEndpointsFor(policy platform.SignInPolicy) signInEndpoints {
	return signInEndpoints{port: h.deps.HTTP, policy: policy}
}

// post sends one form to endpoint.
func (e signInEndpoints) post(ctx context.Context, endpoint string, form url.Values, basic *platform.BasicAuth) (platform.FormAnswer, error) {
	return platform.PostSignInForm(ctx, platform.ToolServerSignInClient(e.port, e.policy), endpoint, form, basic)
}
