package services

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// copyCapabilities are what a copy back needs: the history to read and the clipboard to write.
var copyCapabilities = []api.Capability{api.CapabilityClipboardHistory, api.CapabilityDesktopClipboard}

func rememberEntry(t *testing.T, history *clipboard.History, entry clipboard.Entry) clipboard.Entry {
	t.Helper()
	now := time.Now()
	entry.CreatedAt, entry.UsedAt = now, now
	if err := history.Remember(entry); err != nil {
		t.Fatal(err)
	}
	return entry
}

// serveAs sends one call as the extension method names it, such as a search or a palette run.
func serveAs(t *testing.T, h *Handler, method, service, op string, args any) protocol.ServiceReply {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	ctx := protocol.WithRequestMethod(context.Background(), method)
	return h.Serve(ctx, protocol.ServiceCall{CallID: 1, Service: service, Op: op, Args: raw})
}

func copyFound(t *testing.T, h *Handler, id string) bool {
	t.Helper()
	var found bool
	if err := jsonInto(mustOK(t, serveRun(t, h, protocol.ServiceClipboardHistory, protocol.OpCopy, protocol.KeyArgs{Key: id})), &found); err != nil {
		t.Fatal(err)
	}
	return found
}

func TestCopyPutsAHistoryEntryBackWithItsFormats(t *testing.T) {
	host, deps := newDesktopHost(t)
	entry := rememberEntry(t, host.history, clipboard.Entry{ID: clipboard.HTMLID("<b>bold</b>"), Kind: clipboard.KindHTML, Text: "bold", Original: "<b>bold</b>"})
	if !copyFound(t, desktopHandler(t, deps, copyCapabilities...), entry.ID) {
		t.Fatal("copy did not find the entry")
	}
	if html, _ := host.clipboard.ReadHTML(); html != "<b>bold</b>" {
		t.Fatalf("the clipboard holds HTML %q", html)
	}
	if text, _ := host.clipboard.ReadText(); text != "bold" {
		t.Fatalf("the clipboard holds text %q", text)
	}
}

func TestCopyPutsAnRTFEntryBackAsRTF(t *testing.T) {
	host, deps := newDesktopHost(t)
	rtf := `{\rtf1 \b bold\b0}`
	entry := rememberEntry(t, host.history, clipboard.Entry{ID: clipboard.RTFID(rtf), Kind: clipboard.KindRTF, Text: "bold", Original: rtf})
	if !copyFound(t, desktopHandler(t, deps, copyCapabilities...), entry.ID) {
		t.Fatal("copy did not find the entry")
	}
	got, _ := host.clipboard.ReadRTF()
	text, _ := host.clipboard.ReadText()
	if got != rtf || text != "bold" {
		t.Fatalf("the clipboard holds RTF %q and text %q", got, text)
	}
}

func TestCopyPutsAnRTFEntryBackAsPlainTextWhereTheClipboardCannotOfferRTF(t *testing.T) {
	host, deps := newDesktopHost(t)
	deps.Clipboard = struct{ platform.Clipboard }{host.clipboard}
	rtf := `{\rtf1 plain}`
	entry := rememberEntry(t, host.history, clipboard.Entry{ID: clipboard.RTFID(rtf), Kind: clipboard.KindRTF, Text: "plain", Original: rtf})
	if !copyFound(t, desktopHandler(t, deps, copyCapabilities...), entry.ID) {
		t.Fatal("copy did not find the entry")
	}
	got, _ := host.clipboard.ReadRTF()
	text, _ := host.clipboard.ReadText()
	if got != "" || text != "plain" {
		t.Fatalf("the clipboard holds RTF %q and text %q, want the plain text alone", got, text)
	}
}

func TestCopyOfAnEntryNoLongerInHistoryReportsNotFound(t *testing.T) {
	host, deps := newDesktopHost(t)
	if err := host.clipboard.WriteText("kept"); err != nil {
		t.Fatal(err)
	}
	if copyFound(t, desktopHandler(t, deps, copyCapabilities...), "gone") {
		t.Fatal("copy found an entry that is not in history")
	}
	if text, _ := host.clipboard.ReadText(); text != "kept" {
		t.Fatalf("a missing entry changed the clipboard to %q", text)
	}
}

func TestCopyNeedsTheClipboardHistoryCapability(t *testing.T) {
	host, deps := newDesktopHost(t)
	rememberText(t, host.history, "draft")
	h := desktopHandler(t, deps, api.CapabilityDesktopClipboard)
	requireCode(t, serveRun(t, h, protocol.ServiceClipboardHistory, protocol.OpCopy, protocol.KeyArgs{Key: clipboard.TextID("draft")}), api.CodePermission, "clipboard.history")
}

func TestCopyNeedsTheClipboardWriteCapability(t *testing.T) {
	host, deps := newDesktopHost(t)
	rememberText(t, host.history, "draft")
	h := desktopHandler(t, deps, api.CapabilityClipboardHistory)
	requireCode(t, serveRun(t, h, protocol.ServiceClipboardHistory, protocol.OpCopy, protocol.KeyArgs{Key: clipboard.TextID("draft")}), api.CodePermission, string(api.CapabilityDesktopClipboard))
	if text, _ := host.clipboard.ReadText(); text != "" {
		t.Fatalf("a refused copy changed the clipboard to %q", text)
	}
}

func TestCopyIsRefusedOutsideAnAction(t *testing.T) {
	host, deps := newDesktopHost(t)
	rememberText(t, host.history, "draft")
	h := desktopHandler(t, deps, copyCapabilities...)
	for _, method := range []string{"", protocol.MethodSearch, protocol.MethodRoot, protocol.MethodLoad, protocol.MethodAITool, protocol.MethodProgram} {
		requireCode(t, serveAs(t, h, method, protocol.ServiceClipboardHistory, protocol.OpCopy, protocol.KeyArgs{Key: clipboard.TextID("draft")}), api.CodePermission, "palette action")
	}
	if text, _ := host.clipboard.ReadText(); text != "" {
		t.Fatalf("a copy outside an action changed the clipboard to %q", text)
	}
}
