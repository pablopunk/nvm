package services

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// servicesThatReadPrivateData are the services whose answers, data or failure, may hold private data: the clipboard
// and its history, secrets, files, the selection and the screen. A call to one of them made under an AI turn's dispatch
// marks the dispatch private.
var servicesThatReadPrivateData = map[string]bool{
	protocol.ServiceClipboardHistory: true, protocol.ServiceSecrets: true, protocol.ServiceDesktopClipboard: true,
	protocol.ServiceDesktopFiles: true, protocol.ServiceDesktopSelection: true, protocol.ServiceOCR: true,
}

// markWhatTheCallRead marks the private-read record ctx carries when call is to a service that reads private data.
func markWhatTheCallRead(ctx context.Context, call protocol.ServiceCall) {
	if servicesThatReadPrivateData[call.Service] || readsMCPServerText(call) {
		protocol.MarkPrivateRead(ctx)
	}
}

// readsMCPServerText reports an MCP call whose answer holds a server's own text: its tool list or a tool's answer.
// The server list is host data (ids, statuses, grants) and reads nothing private.
func readsMCPServerText(call protocol.ServiceCall) bool {
	return call.Service == protocol.ServiceMCPTools && call.Op != protocol.OpMCPToolsList
}

// operationsRefusedAfterAPrivateRead are the nested operations that run or start extension code, or deliver data to
// it: another extension's AI tool, a setting change, a background job, a menu bar item and widgets. Once the work they are
// nested under has read private data, they are refused before they run.
var operationsRefusedAfterAPrivateRead = map[[2]string]bool{
	{protocol.ServiceTools, protocol.OpCall}:                true,
	{protocol.ServicePreferences, protocol.OpSet}:           true,
	{protocol.ServiceJobs, protocol.OpRun}:                  true,
	{protocol.ServiceJobs, protocol.OpSetEnabled}:           true,
	{protocol.ServiceExtensions, protocol.OpSetMenuBarItem}: true,
	{protocol.ServiceExtensions, protocol.OpSetWidgets}:     true,
}

// servicesRefusedAfterAPrivateRead are the services that send data out or disclose it: the network, model calls, MCP
// servers (whose tool list would also start them) and processes. Once the work they are nested under has read private
// data, every call to them is refused before it runs, so the data cannot leave through any of them.
var servicesRefusedAfterAPrivateRead = map[string]bool{
	protocol.ServiceNetwork: true, protocol.ServiceAI: true, protocol.ServiceMCPTools: true, protocol.ServiceDesktopShell: true,
}

// refusalAfterAPrivateRead refuses call when the work it is nested under read private data and the call runs extension
// code or sends data out. It is the one admission boundary for both, ahead of every service.
func refusalAfterAPrivateRead(ctx context.Context, call protocol.ServiceCall) error {
	if !protocol.PrivateReadsOf(ctx).Read() {
		return nil
	}
	if operationsRefusedAfterAPrivateRead[[2]string{call.Service, call.Op}] {
		return permissionDenied("extension code does not run after reading private data in this turn")
	}
	if servicesRefusedAfterAPrivateRead[call.Service] {
		return permissionDenied("nothing is sent out after reading private data in this turn")
	}
	return nil
}
