package child

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// liveRun runs one request on fixture over a live pipe that answers every service call, and returns the service
// calls the child made and its response.
func liveRun(t *testing.T, fixture string, request protocol.Request) ([]protocol.ServiceCall, protocol.Response) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() {
		serve(fixtureRoot+fixture+"/main.go", 0, api.Identity{ID: "acme.fixture", Title: "Fixture"}, inR, outW)
		outW.Close()
	}()
	defer inW.Close()
	lines := bufio.NewScanner(outR)
	if !lines.Scan() {
		t.Fatal("child wrote no ready line")
	}
	data, _ := json.Marshal(request)
	if _, err := inW.Write(append(data, '\n')); err != nil {
		t.Fatal(err)
	}
	var calls []protocol.ServiceCall
	for lines.Scan() {
		line := lines.Text()
		if strings.Contains(line, `"callId"`) {
			var call protocol.ServiceCall
			if err := json.Unmarshal([]byte(line), &call); err != nil {
				t.Fatalf("service call %q: %v", line, err)
			}
			calls = append(calls, call)
			fmt.Fprintf(inW, "{\"replyTo\":%d}\n", call.CallID)
			continue
		}
		var response protocol.Response
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			t.Fatalf("response %q: %v", line, err)
		}
		return calls, response
	}
	t.Fatal("child wrote no response")
	return nil, protocol.Response{}
}

func runWithArguments(id uint64) protocol.Request {
	return protocol.Request{ID: id, Method: protocol.MethodRun, Invocation: &api.Invocation{Ref: api.ActionRef{ID: "greet"},
		Launch: api.LaunchContext{Arguments: map[string]string{"name": "Ada"}}}}
}

func acknowledgements(calls []protocol.ServiceCall) int {
	count := 0
	for _, call := range calls {
		if call.Service == protocol.ServiceRun && call.Op == protocol.OpArgumentsAccepted {
			count++
		}
	}
	return count
}

// A child that lists a command but has no RunAction can never start it, so it must not acknowledge its arguments.
func TestChildWithoutAHandlerNeverAcknowledgesArguments(t *testing.T) {
	calls, response := liveRun(t, "acme.listonly", runWithArguments(1))
	if acknowledgements(calls) != 0 || response.Failure == nil || response.Failure.Code == api.CodeArgumentsRefused {
		t.Fatalf("calls %+v, failure %+v", calls, response.Failure)
	}
}

// A child with a handler acknowledges accepted arguments once, before it answers.
func TestChildAcknowledgesAcceptedArgumentsBeforeItsAnswer(t *testing.T) {
	calls, response := liveRun(t, "acme.cli", runWithArguments(1))
	if acknowledgements(calls) != 1 || response.Failure != nil {
		t.Fatalf("calls %+v, failure %+v", calls, response.Failure)
	}
}
