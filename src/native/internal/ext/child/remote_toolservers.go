package child

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// remoteToolServers is the MCP server management of the built-in "MCP Servers": the host owns the servers, their
// approvals and their credentials, and answers with host data only.
type remoteToolServers struct {
	link *hostLink
}

func (t remoteToolServers) call(op string, args, into any) error {
	return t.link.Call(protocol.ServiceToolServers, op, args, into)
}

func (t remoteToolServers) List() ([]api.ToolServer, error) {
	var servers []api.ToolServer
	err := t.call(protocol.OpToolServersList, nil, &servers)
	return servers, err
}

func (t remoteToolServers) Refresh() ([]api.ToolServer, error) {
	var servers []api.ToolServer
	err := t.call(protocol.OpToolServersRefresh, nil, &servers)
	return servers, err
}

func (t remoteToolServers) Tools(serverID string) ([]api.ToolServerTool, error) {
	var tools []api.ToolServerTool
	err := t.call(protocol.OpToolServersTools, protocol.ToolServerArgs{Server: serverID}, &tools)
	return tools, err
}

func (t remoteToolServers) Test(serverID string) (int, error) {
	var answer protocol.ToolServerTestAnswer
	err := t.call(protocol.OpToolServersTest, protocol.ToolServerArgs{Server: serverID}, &answer)
	return answer.Tools, err
}

func (t remoteToolServers) SetEnabled(serverID string, enabled bool) error {
	return t.call(protocol.OpToolServersSetEnabled, protocol.ToolServerArgs{Server: serverID, Enabled: enabled}, nil)
}

func (t remoteToolServers) Approve(serverID, plan string) error {
	return t.call(protocol.OpToolServersApprove, protocol.ToolServerArgs{Server: serverID, Plan: plan}, nil)
}

func (t remoteToolServers) Remove(serverID string) error {
	return t.call(protocol.OpToolServersRemove, protocol.ToolServerArgs{Server: serverID}, nil)
}

func (t remoteToolServers) UseExistingCredential(serverID, plan, kind, name string) error {
	args := protocol.ToolServerArgs{Server: serverID, Plan: plan, Kind: kind, Name: name}
	return t.call(protocol.OpToolServersUseExisting, args, nil)
}

func (t remoteToolServers) SignOut(serverID string) error {
	return t.call(protocol.OpToolServersSignOut, protocol.ToolServerArgs{Server: serverID}, nil)
}

func (t remoteToolServers) Grants(serverID string) ([]api.ToolServerGrant, error) {
	var grants []api.ToolServerGrant
	err := t.call(protocol.OpToolServersGrants, protocol.ToolServerArgs{Server: serverID}, &grants)
	return grants, err
}

func (t remoteToolServers) RevokeGrant(serverID string, grant api.ToolServerGrant) error {
	return t.call(protocol.OpToolServersRevokeGrant, protocol.ToolServerArgs{Server: serverID, Grant: &grant}, nil)
}

func (t remoteToolServers) ImportSources() ([]api.ToolServerImportSource, error) {
	var sources []api.ToolServerImportSource
	err := t.call(protocol.OpToolServersImportSources, nil, &sources)
	return sources, err
}

func (t remoteToolServers) PreviewImport(source string) (api.ToolServerImportPreview, error) {
	return t.preview(protocol.OpToolServersPreviewImport, protocol.ToolServerImportArgs{Source: source})
}

func (t remoteToolServers) HeldImport(token string) (api.ToolServerImportPreview, error) {
	return t.preview(protocol.OpToolServersHeldImport, protocol.ToolServerImportArgs{Token: token})
}

func (t remoteToolServers) preview(op string, args protocol.ToolServerImportArgs) (api.ToolServerImportPreview, error) {
	var preview api.ToolServerImportPreview
	err := t.call(op, args, &preview)
	return preview, err
}

func (t remoteToolServers) SaveImport(token string) ([]string, error) {
	var answer protocol.ToolServerSavedAnswer
	err := t.call(protocol.OpToolServersSaveImport, protocol.ToolServerImportArgs{Token: token}, &answer)
	return answer.Servers, err
}
