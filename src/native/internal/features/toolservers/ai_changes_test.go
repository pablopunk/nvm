package toolservers

import (
	"context"
	"errors"
	"testing"
)

// TestAnAIDisableThenEnableTurnsTheServerOffAndOn: each change is prepared from host data, then made; enable approves
// nothing new.
func TestAnAIDisableThenEnableTurnsTheServerOffAndOn(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	h.approve("echo")
	disable, err := h.host.PrepareChange(ctx, "echo", ChangeDisable)
	if err != nil || disable.Plan == nil || disable.Plan.Program == nil {
		t.Fatalf("prepared disable = %+v, %v", disable, err)
	}
	if err := h.host.ApplyChange(ctx, disable); err != nil {
		t.Fatal(err)
	}
	if server, _ := mustRead(t, h).Server("echo"); !server.Disabled {
		t.Fatal("the server is still enabled")
	}
	enable, err := h.host.PrepareChange(ctx, "echo", ChangeEnable)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.ApplyChange(ctx, enable); err != nil {
		t.Fatal(err)
	}
	if server, _ := mustRead(t, h).Server("echo"); server.Disabled {
		t.Fatal("the server is still disabled")
	}
}

// TestAnAIEnableOfAServerThatChangedSinceTheQuestionIsRefused: the enable is bound to the plan the question showed.
func TestAnAIEnableOfAServerThatChangedSinceTheQuestionIsRefused(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	if err := h.host.SetEnabled(ctx, "echo", false); err != nil {
		t.Fatal(err)
	}
	enable, err := h.host.PrepareChange(ctx, "echo", ChangeEnable)
	if err != nil {
		t.Fatal(err)
	}
	h.programs.Replace(echoProgram)
	if err := h.host.ApplyChange(ctx, enable); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("enable = %v, want ErrPlanChanged", err)
	}
	if server, _ := mustRead(t, h).Server("echo"); !server.Disabled {
		t.Fatal("a changed server was enabled")
	}
}

// TestAnAIRemoveForgetsTheServerAndKeepsATombstone: the entry goes, and the same id is not accepted on first sight.
func TestAnAIRemoveForgetsTheServerAndKeepsATombstone(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	h.approve("echo")
	remove, err := h.host.PrepareChange(ctx, "echo", ChangeRemove)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.ApplyChange(ctx, remove); err != nil {
		t.Fatal(err)
	}
	if _, ok := mustRead(t, h).Server("echo"); ok {
		t.Fatal("the server is still in mcp.json")
	}
	if err := h.host.ApplyChange(ctx, remove); !errors.Is(err, ErrUnknownServer) {
		t.Fatalf("second remove = %v, want ErrUnknownServer", err)
	}
}

func TestAnAIChangeNamesAKnownServerAndKind(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	if _, err := h.host.PrepareChange(ctx, "missing", ChangeDisable); !errors.Is(err, ErrUnknownServer) {
		t.Fatalf("missing server = %v", err)
	}
	if _, err := h.host.PrepareChange(ctx, "echo", "approve"); !errors.Is(err, ErrUnknownChange) {
		t.Fatalf("unknown kind = %v", err)
	}
}

func mustRead(t *testing.T, h *hostHarness) Config {
	t.Helper()
	config, err := h.file.Read()
	if err != nil {
		t.Fatal(err)
	}
	return config
}
