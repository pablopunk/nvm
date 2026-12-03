package supervisor

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

func TestArgumentsAcceptanceIsForwardedOnceAndOnlyForARunWithArguments(t *testing.T) {
	accepted := protocol.ServiceCall{Service: protocol.ServiceRun, Op: protocol.OpArgumentsAccepted}
	withArgs := protocol.Request{Method: protocol.MethodRun, Invocation: &api.Invocation{Launch: api.LaunchContext{Arguments: map[string]string{"n": "1"}}}}
	plain := protocol.Request{Method: protocol.MethodRun, Invocation: &api.Invocation{}}
	search := protocol.Request{Method: protocol.MethodSearch}
	seen := false
	if !forwardsArgumentsAcceptance(withArgs, accepted, &seen) || forwardsArgumentsAcceptance(withArgs, accepted, &seen) {
		t.Fatal("the first acceptance of a run with arguments must pass, and only once")
	}
	for name, req := range map[string]protocol.Request{"plain run": plain, "search": search} {
		fresh := false
		if forwardsArgumentsAcceptance(req, accepted, &fresh) {
			t.Errorf("%s: acceptance forwarded", name)
		}
	}
	other := false
	if forwardsArgumentsAcceptance(withArgs, protocol.ServiceCall{Service: protocol.ServiceRun, Op: "other"}, &other) {
		t.Error("an unknown signal was forwarded")
	}
}
