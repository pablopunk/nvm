package toolservers

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const otherProgram = "/usr/local/bin/other-mcp"

// twoServerConfig writes echo with unusual spacing, so any rewrite of the document reformats its entry.
const twoServerConfig = `{"mcpServers":{"echo":{ "command" :  "echo-mcp",  "args": ["--stdio"] },"other":{"command":"other-mcp"}}}`

// TestSavingAnotherServerDoesNotApproveAReplacedProgram: a save of one server rewrites the whole document, which
// reformats every other entry. That rewrite is not a hand edit, so a program replaced at the same path stays changed
// since approval and does not start.
func TestSavingAnotherServerDoesNotApproveAReplacedProgram(t *testing.T) {
	h := newHostHarness(t, twoServerConfig)
	h.programs.Install(otherProgram, newEchoServer().main)
	ctx := context.Background()
	h.approve("echo")
	h.approve("other")
	h.programs.Replace(echoProgram)
	if err := h.host.SetEnabled(ctx, "other", false); err != nil {
		t.Fatal(err)
	}
	if status := h.overview("echo").Status; status != StatusChanged {
		t.Fatalf("status = %s; want changed since approval after another server's save", status)
	}
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrChangedSinceApproval) {
		t.Fatalf("err = %v; want the replaced program refused", err)
	}
}

// TestApproveRefusesAProgramReplacedWhileTheQuestionWasOpen: the approval names the plan the question showed, so a
// program swapped in while it was open is not approved.
func TestApproveRefusesAProgramReplacedWhileTheQuestionWasOpen(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	h.approve("echo")
	h.programs.Replace(echoProgram)
	shown := h.plan("echo").Fingerprint()
	h.programs.Replace(echoProgram)
	if err := h.host.Approve(context.Background(), "echo", shown); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("err = %v; want the swap during the question refused", err)
	}
	if status := h.overview("echo").Status; status != StatusChanged {
		t.Fatalf("status = %s; want still changed since approval", status)
	}
}

// TestCredentialReuseAndPromptRefuseAPlanChangedSinceShown: neither "Use existing" nor the masked prompt applies to a
// plan other than the one the row showed, so a stored token never goes to a destination the user did not see.
func TestCredentialReuseAndPromptRefuseAPlanChangedSinceShown(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	h.storeToken(h.approve("echo"), "t1")
	if err := h.host.ReplaceEntry(ctx, "echo", `{"command":"echo-mcp","args":["--v2"],"env":{"ECHO_TOKEN":"${secret:token}"}}`); err != nil {
		t.Fatal(err)
	}
	shown := h.plan("echo").Fingerprint()
	if err := h.host.ReplaceEntry(ctx, "echo", `{"command":"echo-mcp","args":["--v3"],"env":{"ECHO_TOKEN":"${secret:token}"}}`); err != nil {
		t.Fatal(err)
	}
	if err := h.host.UseExistingCredential(ctx, "echo", shown, tokenReference); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("reuse err = %v; want the changed plan refused", err)
	}
	if _, err := h.host.OpenSecretEntry(ctx, "echo", shown, tokenReference); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("prompt err = %v; want the changed plan refused", err)
	}
	if status := h.overview("echo").Status; status != StatusNeedsBinding {
		t.Fatalf("status = %s; want the stored token still not lent", status)
	}
	if err := h.host.UseExistingCredential(ctx, "echo", h.plan("echo").Fingerprint(), tokenReference); err != nil {
		t.Fatal(err)
	}
}

// blockingPrograms is LocalPrograms whose program lookup waits until released, as a slow disk or a huge file does.
type blockingPrograms struct {
	*fake.LocalPrograms
	release chan struct{}
}

func (b blockingPrograms) Identify(ctx context.Context, command string, env map[string]string) (platform.ProgramIdentity, error) {
	<-b.release
	return b.LocalPrograms.Identify(ctx, command, env)
}

// TestCachedOverviewPaintsWithoutResolvingPrograms: the first paint of the list never waits for a program to be
// resolved and hashed. A server never looked at shows as checking, and a fresh overview fills the cache.
func TestCachedOverviewPaintsWithoutResolvingPrograms(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	blocked := blockingPrograms{LocalPrograms: h.programs, release: make(chan struct{})}
	h.host.deps.Programs = blocked
	painted := make(chan []ServerOverview, 1)
	go func() {
		overviews, _ := h.host.CachedOverview()
		painted <- overviews
	}()
	select {
	case overviews := <-painted:
		if len(overviews) != 1 || overviews[0].Status != StatusChecking || overviews[0].Summary != "echo-mcp" {
			t.Fatalf("cached = %+v; want the server checking", overviews)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the cached list waited for the program lookup")
	}
	close(blocked.release)
	h.overview("echo")
	cached, err := h.host.CachedOverview()
	if err != nil || len(cached) != 1 || cached[0].Status != StatusNeedsCredential || cached[0].Plan == nil {
		t.Fatalf("cached = %+v, %v; want the fresh overview cached", cached, err)
	}
}
