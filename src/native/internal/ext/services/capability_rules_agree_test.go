package services

import (
	"context"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/sourcecheck"
)

// gatedCall pairs a source expression with the host operation it reaches.
type gatedCall struct {
	source string
	run    func(h *Handler) protocol.ServiceReply
}

func serviceCall(t *testing.T, service, op string, args any) func(h *Handler) protocol.ServiceReply {
	return func(h *Handler) protocol.ServiceReply { return serve(t, h, service, op, args) }
}

func shellActionCall(h *Handler) protocol.ServiceReply {
	_, err := h.ShellAction(context.Background(), api.ShellCommand{Command: "true"})
	if err == nil {
		return protocol.ServiceReply{}
	}
	failure := failureOf(err)
	return protocol.ServiceReply{Failure: &failure}
}

func gatedCalls(t *testing.T) []gatedCall {
	permission := protocol.PermissionArgs{Kind: api.PermissionAccessibility}
	return []gatedCall{
		{`ctx.Desktop().Shell().Exec("true", nil, api.ShellOptions{})`, serviceCall(t, protocol.ServiceDesktopShell, protocol.OpExec, protocol.ShellExecArgs{Command: "true"})},
		{`ctx.Desktop().Shell().Script("true", api.ShellOptions{})`, serviceCall(t, protocol.ServiceDesktopShell, protocol.OpScript, protocol.ShellScriptArgs{Script: "true"})},
		{`ctx.Desktop().Shell().AppleScript("return 1", api.ShellOptions{})`, serviceCall(t, protocol.ServiceDesktopShell, protocol.OpAppleScript, protocol.ShellScriptArgs{Script: "return 1"})},
		{`ctx.Desktop().Shell().Which("true")`, serviceCall(t, protocol.ServiceDesktopShell, protocol.OpWhich, protocol.ShellWhichArgs{Command: "true"})},
		{`ctx.Desktop().Shell().OpenExternal("https://example.com")`, serviceCall(t, protocol.ServiceDesktopShell, protocol.OpOpenExternal, protocol.URLArgs{URL: "https://example.com"})},
		{`api.Action{Kind: api.ActionShellExec}`, shellActionCall},
		{`ctx.System().Notify("Timer", "Done")`, serviceCall(t, protocol.ServiceSystem, protocol.OpNotify, protocol.NotifyArgs{Title: "Timer", Body: "Done"})},
		{`ctx.System().RequestPermission("accessibility")`, serviceCall(t, protocol.ServiceSystem, protocol.OpRequestPermission, permission)},
		{`ctx.System().OpenPermissionPane("accessibility")`, serviceCall(t, protocol.ServiceSystem, protocol.OpOpenPermissionPane, permission)},
		{`ctx.Desktop().Apps().QuitAll()`, serviceCall(t, protocol.ServiceDesktopApps, protocol.OpQuitAll, nil)},
		{`ctx.Desktop().Apps().List()`, serviceCall(t, protocol.ServiceDesktopApps, protocol.OpList, nil)},
	}
}

func sourceNeeds(expression string) []api.Capability {
	file := "package main\n\nimport \"github.com/pablopunk/nvm/native/internal/ext/api\"\n\nfunc RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {\n\t_ = " + expression + "\n\treturn api.Result{}, nil\n}\n"
	var needs []api.Capability
	for _, use := range sourcecheck.UsesOf(map[string][]byte{"main.go": []byte(file)}) {
		needs = append(needs, use.Capability)
	}
	return needs
}

func without(capabilities []api.Capability, dropped api.Capability) []api.Capability {
	return slices.DeleteFunc(slices.Clone(capabilities), func(c api.Capability) bool { return c == dropped })
}

// TestSourceRulesAgreeWithTheRuntimeGates: what the source check says a call needs is exactly what the host's gate
// asks for. Declaring it passes the gate, and leaving any one of it out is refused for permission.
func TestSourceRulesAgreeWithTheRuntimeGates(t *testing.T) {
	for _, call := range gatedCalls(t) {
		needs := sourceNeeds(call.source)
		if len(needs) == 0 {
			t.Errorf("%s: the source check finds no capability", call.source)
			continue
		}
		_, declared := processHost(t, "darwin", needs...)
		if reply := call.run(declared); isPermissionRefusal(reply) {
			t.Errorf("%s: declared %v, the gate refused: %s", call.source, needs, reply.Failure.Message)
		}
		for _, missing := range needs {
			_, h := processHost(t, "darwin", without(needs, missing)...)
			if reply := call.run(h); !isPermissionRefusal(reply) {
				t.Errorf("%s: without %s the gate did not refuse", call.source, missing)
			}
		}
	}
}

// TestRawShellActionKindIsRefusedByTheRuntimeGate: the source check does not read a kind spelled as a string, so the
// host's gate is what refuses a shell action from an extension without shell.
func TestRawShellActionKindIsRefusedByTheRuntimeGate(t *testing.T) {
	_, h := processHost(t, "darwin", api.CapabilityNotify)
	action := api.Action{Kind: "shell-exec", Shell: &api.ShellCommand{Command: "true"}}
	_, err := h.ShellAction(context.Background(), *action.Shell)
	if failure := failureOf(err); err == nil || failure.Code != api.CodePermission {
		t.Fatalf("err = %v; want a permission refusal", err)
	}
}
