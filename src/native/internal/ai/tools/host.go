package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// HostOperations answers the Extension API's host operations: the same services, operations, checks and admission an
// extension's call meets. A tool that reaches the computer through it shares one definition and one implementation of
// each operation with the extensions, and any host policy on those operations covers the tool too.
type HostOperations interface {
	Serve(ctx context.Context, call protocol.ServiceCall) protocol.ServiceReply
}

// HostIdentity is who the conversation's tools are to the host services. It is fixed here: the model cannot choose it
// and a user cannot install it.
var HostIdentity = api.Identity{ID: "nevermind.assistant.tools", Title: "Assistant tools"}

// hostCapabilities are the whole of what the conversation's tools may ask the host services for. Quitting every app,
// the shell and everything else stay out of reach.
var hostCapabilities = []api.Capability{api.CapabilityDesktopApps}

// HostManifest is the manifest the host services answer the conversation's tools under.
func HostManifest() api.Manifest {
	return api.Manifest{Identity: HostIdentity, Capabilities: append([]api.Capability(nil), hostCapabilities...)}
}

// callHost runs one host operation with args and decodes its result into result, which may be nil. The call and its
// result are plain JSON, the shape an extension child sends and reads.
func callHost(ctx context.Context, host HostOperations, service, op string, args, result any) error {
	call := protocol.ServiceCall{Service: service, Op: op}
	if args != nil {
		encoded, err := json.Marshal(args)
		if err != nil {
			return fmt.Errorf("encode the %s %s arguments: %w", service, op, err)
		}
		call.Args = encoded
	}
	reply := host.Serve(ctx, call)
	if reply.Failure != nil {
		return hostFailure(*reply.Failure)
	}
	if result == nil || len(reply.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(reply.Data, result); err != nil {
		return fmt.Errorf("read the %s %s result: %w", service, op, err)
	}
	return nil
}

// hostFailure is the error a tool returns for a refused or failed host operation: the host's own words, which never
// carry the program's or the model's.
func hostFailure(failure api.Failure) error {
	if failure.Message == "" {
		return errors.New(string(failure.Code))
	}
	return errors.New(failure.Message)
}
