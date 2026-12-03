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

// serveToolServers answers the toolServers calls. Only built-in extensions may make them; every answer is host data,
// never a credential value.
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
		return listToolServers(ctx, port.Host)
	case protocol.OpToolServersImportSources:
		return importSources(port), nil
	case protocol.OpToolServersPreviewImport, protocol.OpToolServersSaveImport:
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
	case protocol.OpToolServersSetEnabled:
		return nil, host.SetEnabled(ctx, args.Server, args.Enabled)
	case protocol.OpToolServersApprove:
		return nil, host.Approve(ctx, args.Server)
	case protocol.OpToolServersEntry:
		entry, err := host.Entry(args.Server)
		return protocol.ToolServerEntryAnswer{Entry: entry}, err
	case protocol.OpToolServersReplaceEntry:
		return nil, host.ReplaceEntry(ctx, args.Server, args.Entry)
	case protocol.OpToolServersRemove:
		return nil, host.Remove(ctx, args.Server)
	case protocol.OpToolServersUseExisting:
		return nil, host.UseExistingCredential(ctx, args.Server, toolservers.Reference{Kind: toolservers.ReferenceKind(args.Kind), Name: args.Name})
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
	if op == protocol.OpToolServersSaveImport {
		preview, err := port.Host.SaveHeldImport(ctx, args.Token)
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(preview.Servers))
		for _, server := range preview.Servers {
			ids = append(ids, server.ID)
		}
		return protocol.ToolServerSavedAnswer{Servers: ids}, nil
	}
	token, preview, err := previewImport(ctx, port, args.Source, args.Text)
	if err != nil {
		return nil, err
	}
	return importPreviewOf(token, preview), nil
}

// previewImport previews an app's list, pasted JSON or a typed command line or URL.
func previewImport(ctx context.Context, port *ToolServersPort, source, text string) (string, toolservers.ImportPreview, error) {
	switch source {
	case api.ToolServerSourcePasted:
		return port.Host.PreviewImportData(ctx, toolservers.ImportPasted, []byte(text))
	case api.ToolServerSourceTyped:
		data, err := toolservers.AddedServerJSON(text)
		if err != nil {
			return "", toolservers.ImportPreview{}, err
		}
		return port.Host.PreviewImportData(ctx, toolservers.ImportPasted, data)
	}
	for _, location := range port.Locations {
		if string(location.Source) == source {
			return port.Host.PreviewImportFile(ctx, location)
		}
	}
	return "", toolservers.ImportPreview{}, invalid("no import source %q", source)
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
