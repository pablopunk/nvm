package services

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// gatedOperation is one host call the broad system declaration granted before the split, and the capability it needs.
type gatedOperation struct {
	name    string
	service string
	op      string
	args    any
	needs   api.Capability
}

var operationsSystemGranted = []gatedOperation{
	{"exec", protocol.ServiceDesktopShell, protocol.OpExec, protocol.ShellExecArgs{Command: "true"}, api.CapabilityShell},
	{"script", protocol.ServiceDesktopShell, protocol.OpScript, protocol.ShellScriptArgs{Script: "true"}, api.CapabilityShell},
	{"which", protocol.ServiceDesktopShell, protocol.OpWhich, protocol.ShellWhichArgs{Command: "true"}, api.CapabilityShell},
	{"notify", protocol.ServiceSystem, protocol.OpNotify, protocol.NotifyArgs{Title: "Timer", Body: "Done"}, api.CapabilityNotify},
	{"quit all", protocol.ServiceDesktopApps, protocol.OpQuitAll, nil, api.CapabilityAppsControl},
	{"request permission", protocol.ServiceSystem, protocol.OpRequestPermission, protocol.PermissionArgs{Kind: "accessibility"}, api.CapabilitySystem},
	{"open permission pane", protocol.ServiceSystem, protocol.OpOpenPermissionPane, protocol.PermissionArgs{Kind: "accessibility"}, api.CapabilitySystem},
}

func isPermissionRefusal(reply protocol.ServiceReply) bool {
	return reply.Failure != nil && reply.Failure.Code == api.CodePermission
}

// declaredHandler declares desktop.apps too, so quit all reaches its own gate instead of the apps service's.
func declaredHandler(t *testing.T, declared api.Capability) *Handler {
	t.Helper()
	_, h := processHost(t, "darwin", api.CapabilityDesktopApps, declared)
	return h
}

// TestSystemStillGrantsEveryOperationItGrantedBefore: no call is refused for permission under the legacy name.
func TestSystemStillGrantsEveryOperationItGrantedBefore(t *testing.T) {
	h := declaredHandler(t, api.CapabilitySystem)
	for _, operation := range operationsSystemGranted {
		if reply := serve(t, h, operation.service, operation.op, operation.args); isPermissionRefusal(reply) {
			t.Errorf("%s was refused under system: %s", operation.name, reply.Failure.Message)
		}
	}
}

// TestIntentCapabilityGrantsOnlyItsOwnOperations: each narrow name passes its own gate and is refused at every other,
// with a failure that names the missing capability.
func TestIntentCapabilityGrantsOnlyItsOwnOperations(t *testing.T) {
	for _, declared := range []api.Capability{api.CapabilityShell, api.CapabilityNotify, api.CapabilityAppsControl} {
		h := declaredHandler(t, declared)
		for _, operation := range operationsSystemGranted {
			reply := serve(t, h, operation.service, operation.op, operation.args)
			if operation.needs == declared {
				if isPermissionRefusal(reply) {
					t.Errorf("%s: %s was refused: %s", declared, operation.name, reply.Failure.Message)
				}
				continue
			}
			requireCode(t, reply, api.CodePermission, string(operation.needs))
		}
	}
}

// TestUndeclaredOperationsAreRefused: with none of the names declared, every operation is refused.
func TestUndeclaredOperationsAreRefused(t *testing.T) {
	h := declaredHandler(t, api.CapabilityDesktopFiles)
	for _, operation := range operationsSystemGranted {
		requireCode(t, serve(t, h, operation.service, operation.op, operation.args), api.CodePermission, string(operation.needs))
	}
}
