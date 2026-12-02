package services

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
)

func TestCopyPutsAHistoryEntryBackWithItsFormats(t *testing.T) {
	host, deps := newDesktopHost(t)
	now := time.Now()
	entry := clipboard.Entry{ID: clipboard.HTMLID("<b>bold</b>"), Kind: clipboard.KindHTML, Text: "bold", Original: "<b>bold</b>", CreatedAt: now, UsedAt: now}
	if err := host.history.Remember(entry); err != nil {
		t.Fatal(err)
	}
	h := desktopHandler(t, deps, api.CapabilityClipboardHistory)
	var found bool
	if err := jsonInto(mustOK(t, serve(t, h, protocol.ServiceClipboardHistory, protocol.OpCopy, protocol.KeyArgs{Key: entry.ID})), &found); err != nil || !found {
		t.Fatalf("copy found %v (%v)", found, err)
	}
	if html, _ := host.clipboard.ReadHTML(); html != "<b>bold</b>" {
		t.Fatalf("the clipboard holds HTML %q", html)
	}
	if text, _ := host.clipboard.ReadText(); text != "bold" {
		t.Fatalf("the clipboard holds text %q", text)
	}
}

func TestCopyOfAnEntryNoLongerInHistoryReportsNotFound(t *testing.T) {
	host, deps := newDesktopHost(t)
	if err := host.clipboard.WriteText("kept"); err != nil {
		t.Fatal(err)
	}
	h := desktopHandler(t, deps, api.CapabilityClipboardHistory)
	var found bool
	if err := jsonInto(mustOK(t, serve(t, h, protocol.ServiceClipboardHistory, protocol.OpCopy, protocol.KeyArgs{Key: "gone"})), &found); err != nil || found {
		t.Fatalf("copy found %v (%v)", found, err)
	}
	if text, _ := host.clipboard.ReadText(); text != "kept" {
		t.Fatalf("a missing entry changed the clipboard to %q", text)
	}
}

func TestCopyNeedsTheClipboardHistoryCapability(t *testing.T) {
	host, deps := newDesktopHost(t)
	rememberText(t, host.history, "draft")
	h := desktopHandler(t, deps, api.CapabilityDesktopClipboard)
	requireCode(t, serve(t, h, protocol.ServiceClipboardHistory, protocol.OpCopy, protocol.KeyArgs{Key: clipboard.TextID("draft")}), api.CodePermission, "clipboard.history")
}
