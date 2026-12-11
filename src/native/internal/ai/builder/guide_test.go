package builder

import (
	"context"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// A conversation bound to no extension writes a new one only after it read the guide in the same turn.
func TestAWriteBeforeTheGuideIsRefused(t *testing.T) {
	conversation := newFakeConversation(builderChat("chat-1"))
	extensions := newFakeExtensions()
	w := New(conversation, extensions, synchronous)
	toolset := w.Toolset("chat-1")
	conversation.active["chat-1"] = toolset.BuilderTurn
	write, _ := toolset.Registry.Lookup(writeToolName)
	if _, err := write.Run(context.Background(), clockArgs(t)); err == nil || !strings.Contains(err.Error(), guideToolName) {
		t.Fatalf("err = %v, want the guide first", err)
	}
	if len(extensions.installs) != 0 {
		t.Fatal("a write before the guide installed")
	}
	readGuide(toolset)
	if _, err := write.Run(context.Background(), clockArgs(t)); err != nil {
		t.Fatalf("write after the guide: %v", err)
	}
}

// A turn that read private data writes no extension, guide or not: the extension's code could carry what it read.
func TestAWriteInAPrivateTurnIsRefused(t *testing.T) {
	extensions := newFakeExtensions()
	w := New(newFakeConversation(builderChat("chat-1")), extensions, synchronous)
	private := &agent.PrivateData{}
	private.MarkRead()
	ctx := agent.WithPrivateData(context.Background(), private)
	if _, err := writeForTest(w, ctx, "chat-1", clockArgs(t)); err == nil || err.Error() != privateTurnText {
		t.Fatalf("err = %v, want the private turn refusal", err)
	}
	if len(extensions.installs) != 0 {
		t.Fatal("a private turn installed")
	}
}

// The guide is longer than a tool's usual result, so it sets its own limit, and the whole guide fits under it.
func TestTheGuideArrivesWhole(t *testing.T) {
	w := New(newFakeConversation(), newFakeExtensions(), synchronous)
	tool, _ := w.Toolset("chat-1").Registry.Lookup(guideToolName)
	if len(w.Guide()) <= agent.DefaultMaxOutputBytes || len(w.Guide()) > tool.MaxOutputBytes {
		t.Fatalf("guide %d bytes, its limit %d, the usual limit %d", len(w.Guide()), tool.MaxOutputBytes, agent.DefaultMaxOutputBytes)
	}
}

// A conversation started to write an extension carries the guide in its instruction, so it writes without reading it.
func TestAConversationStartedToBuildWritesWithoutReadingTheGuide(t *testing.T) {
	started := builderChat("chat-1")
	started.Builds = true
	conversation := newFakeConversation(started)
	w := New(conversation, newFakeExtensions(), synchronous)
	toolset := w.Toolset("chat-1")
	conversation.active["chat-1"] = toolset.BuilderTurn
	write, _ := toolset.Registry.Lookup(writeToolName)
	if _, err := write.Run(context.Background(), clockArgs(t)); err != nil {
		t.Fatalf("write: %v", err)
	}
}
