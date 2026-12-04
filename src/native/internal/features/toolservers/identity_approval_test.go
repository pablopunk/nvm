package toolservers

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// assertReplacedProgramDoesNotStart checks that a server whose program was replaced stays changed since approval and
// that nothing was started.
func assertReplacedProgramDoesNotStart(t *testing.T, h *hostHarness, serverID string) {
	t.Helper()
	if status := h.overview(serverID).Status; status != StatusChanged && status != StatusNeedsApproval {
		t.Fatalf("status = %s; want the replaced program waiting for approval", status)
	}
	if _, err := h.host.Start(context.Background(), serverID); !errors.Is(err, ErrChangedSinceApproval) && !errors.Is(err, ErrNotApproved) {
		t.Fatalf("start = %v; want the replaced program refused", err)
	}
	if starts := len(h.programs.Starts()); starts != 0 {
		t.Fatalf("%d programs started; want none", starts)
	}
}

// TestTimeoutOnlyHandEditDoesNotApproveAReplacedProgram: a hand edit of the entry is accepted as config, but it never
// approves a program identity, so a program replaced at the same path stays changed since approval.
func TestTimeoutOnlyHandEditDoesNotApproveAReplacedProgram(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	h.approve("echo")
	h.programs.Replace(echoProgram)
	h.files.Seed(testConfigPath, []byte(`{"mcpServers":{"echo":{"command":"echo-mcp","timeout":30}}}`))
	assertReplacedProgramDoesNotStart(t, h, "echo")
}

// TestPaletteSaveOfAnUnchangedEntryDoesNotApproveAReplacedProgram: saving the entry as it is accepts its config only.
func TestPaletteSaveOfAnUnchangedEntryDoesNotApproveAReplacedProgram(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	h.approve("echo")
	h.programs.Replace(echoProgram)
	if err := h.host.ReplaceEntry(context.Background(), "echo", `{"command":"echo-mcp"}`); err != nil {
		t.Fatal(err)
	}
	assertReplacedProgramDoesNotStart(t, h, "echo")
}

// TestHandAddedServerIsNeverApprovedWithoutTheUser: a server that appears in mcp.json waits for the user's approval.
func TestHandAddedServerIsNeverApprovedWithoutTheUser(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	assertReplacedProgramDoesNotStart(t, h, "echo")
}

// TestImportRacingARefreshDoesNotApproveAReplacedProgram: the program is replaced after the preview showed it, and
// refreshes run while the import saves. The save approves only the plan the preview showed, and no refresh approves
// anything, so the imported server waits for the user.
func TestImportRacingARefreshDoesNotApproveAReplacedProgram(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{}}`)
	ctx := context.Background()
	data, err := AddedServerJSON("echo-mcp --imported")
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := h.host.PreviewImportData(ctx, ImportPasted, data)
	if err != nil {
		t.Fatal(err)
	}
	h.programs.Replace(echoProgram)
	var refreshes sync.WaitGroup
	for range 4 {
		refreshes.Add(1)
		go func() {
			defer refreshes.Done()
			for range 10 {
				_, _ = h.host.Overview(ctx)
			}
		}()
	}
	if _, err := h.host.SaveHeldImport(ctx, token); err != nil {
		t.Fatal(err)
	}
	refreshes.Wait()
	assertReplacedProgramDoesNotStart(t, h, "echo-mcp")
}

// TestHandEditOfArgumentsIsAcceptedWhileTheProgramIsUnchanged: a config edit that keeps the approved program needs no
// prompt; the server runs with the new arguments.
func TestHandEditOfArgumentsIsAcceptedWhileTheProgramIsUnchanged(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	h.approve("echo")
	h.files.Seed(testConfigPath, []byte(`{"mcpServers":{"echo":{"command":"echo-mcp","args":["--verbose"]}}}`))
	if status := h.overview("echo").Status; status != StatusIdle {
		t.Fatalf("status = %s; want the edit accepted", status)
	}
	if _, err := h.host.Start(context.Background(), "echo"); err != nil {
		t.Fatal(err)
	}
}

// TestScrubbingCoversEncodedAndStrippedForms: a server may echo a credential base64 encoded, URL-escaped or without
// its header scheme; none of those forms survives.
func TestScrubbingCoversEncodedAndStrippedForms(t *testing.T) {
	const token = "c4n4ry+s3cret/7f3a=="
	forms := secretForms([]string{"Bearer " + token})
	echoed := []string{
		token, base64.StdEncoding.EncodeToString([]byte(token)), base64.RawStdEncoding.EncodeToString([]byte(token)),
		base64.URLEncoding.EncodeToString([]byte(token)), base64.RawURLEncoding.EncodeToString([]byte(token)),
		url.QueryEscape(token), url.PathEscape(token),
	}
	for _, form := range echoed {
		if scrubbed := scrubText("got "+form+" back", forms); strings.Contains(scrubbed, form) || !strings.Contains(scrubbed, redactedMark) {
			t.Fatalf("%q scrubbed to %q", form, scrubbed)
		}
	}
}

func TestMaskedArgsHideCredentialValuesAndKeepTheRest(t *testing.T) {
	args := []string{"-y", "@scope/server@1.2.3", "--api-key", "k1", "--token=abc", "sk9f8a7d6s5a4f3g2h1j0kq", "/tmp/file.txt", "--verbose"}
	got := strings.Join(MaskedArgs(args), " ")
	want := "-y @scope/server@1.2.3 --api-key •••• --token=•••• •••• /tmp/file.txt --verbose"
	if got != want {
		t.Fatalf("masked = %q; want %q", got, want)
	}
}
