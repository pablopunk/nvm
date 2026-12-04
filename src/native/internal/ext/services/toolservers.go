package services

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// ToolServersPort is the host's MCP servers and the places other apps keep their server lists.
type ToolServersPort struct {
	Host      *toolservers.Host
	Locations []toolservers.ImportLocation
}

// serveToolServers answers the toolServers calls. Only built-in extensions may make them. No call takes a credential
// or raw config text, and every answer is host data scrubbed of credential values.
func (h *Handler) serveToolServers(ctx context.Context, call protocol.ServiceCall) (any, error) {
	if !h.manifest.IsBuiltIn() {
		return nil, unavailable("MCP server management is for built-in extensions only")
	}
	port := h.deps.ToolServers
	if port == nil || port.Host == nil {
		return nil, unavailable("MCP servers are not available in this build")
	}
	switch call.Op {
	case protocol.OpToolServersList:
		return cachedToolServers(port.Host)
	case protocol.OpToolServersRefresh:
		return listToolServers(ctx, port.Host)
	case protocol.OpToolServersImportSources:
		return importSources(port), nil
	case protocol.OpToolServersPreviewImport, protocol.OpToolServersHeldImport, protocol.OpToolServersSaveImport:
		var args protocol.ToolServerImportArgs
		if err := decodeArgs(call.Args, &args); err != nil {
			return nil, err
		}
		return serveToolServerImport(ctx, port, call.Op, args)
	}
	var args protocol.ToolServerArgs
	if err := decodeArgs(call.Args, &args); err != nil {
		return nil, err
	}
	if args.Server == "" {
		return nil, invalid("a server id is required")
	}
	return serveToolServer(ctx, port.Host, call.Op, args)
}

func serveToolServer(ctx context.Context, host *toolservers.Host, op string, args protocol.ToolServerArgs) (any, error) {
	switch op {
	case protocol.OpToolServersTools:
		return serverTools(ctx, host, args.Server)
	case protocol.OpToolServersTest:
		tools, err := host.Test(ctx, args.Server)
		return protocol.ToolServerTestAnswer{Tools: len(tools)}, err
	case protocol.OpToolServersSetEnabled:
		return nil, host.SetEnabled(ctx, args.Server, args.Enabled)
	case protocol.OpToolServersApprove:
		return nil, host.Approve(ctx, args.Server, args.Plan)
	case protocol.OpToolServersRemove:
		return nil, host.Remove(ctx, args.Server)
	case protocol.OpToolServersUseExisting:
		reference := toolservers.Reference{Kind: toolservers.ReferenceKind(args.Kind), Name: args.Name}
		return nil, host.UseExistingCredential(ctx, args.Server, args.Plan, reference)
	case protocol.OpToolServersSignOut:
		return nil, host.SignOut(ctx, args.Server)
	case protocol.OpToolServersGrants:
		return grantsOf(host.Grants(args.Server)), nil
	case protocol.OpToolServersRevokeGrant:
		if args.Grant == nil {
			return nil, invalid("the grant to revoke is required")
		}
		revokeGrant(host, args.Server, *args.Grant)
		return nil, nil
	}
	return nil, invalid("toolServers has no operation %q", op)
}

func serveToolServerImport(ctx context.Context, port *ToolServersPort, op string, args protocol.ToolServerImportArgs) (any, error) {
	switch op {
	case protocol.OpToolServersSaveImport:
		preview, err := port.Host.SaveHeldImport(ctx, args.Token)
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(preview.Servers))
		for _, server := range preview.Servers {
			ids = append(ids, server.ID)
		}
		return protocol.ToolServerSavedAnswer{Servers: ids}, nil
	case protocol.OpToolServersHeldImport:
		preview, err := port.Host.HeldImport(args.Token)
		if err != nil {
			return nil, err
		}
		return importPreviewOf(args.Token, preview), nil
	}
	for _, location := range port.Locations {
		if string(location.Source) == args.Source {
			token, preview, err := port.Host.PreviewImportFile(ctx, location)
			if err != nil {
				return nil, err
			}
			return importPreviewOf(token, preview), nil
		}
	}
	return nil, invalid("no import source %q", args.Source)
}

func importSources(port *ToolServersPort) []api.ToolServerImportSource {
	present := port.Host.PresentImportLocations(port.Locations)
	sources := make([]api.ToolServerImportSource, 0, len(present))
	for _, location := range present {
		sources = append(sources, api.ToolServerImportSource{Source: string(location.Source), Title: location.Title})
	}
	return sources
}

func revokeGrant(host *toolservers.Host, serverID string, grant api.ToolServerGrant) {
	for _, recorded := range host.Grants(serverID) {
		if grantOf(recorded) == grant {
			host.RevokeGrant(serverID, recorded)
		}
	}
}
