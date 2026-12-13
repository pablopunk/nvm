package app

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestAHeldSnippetTravelsAsAChipAndIsSentAsTextOnce(t *testing.T) {
	var holds contextHolds
	chip := holds.hold(chat.Snippet{Name: "Selected text", Text: "the words"})
	if !chat.IsSnippetPath(chip.Path) || chip.Title != "Selected text" {
		t.Fatalf("chip = %+v; want an opaque handle titled by its name", chip)
	}
	attached := chat.Attachments{Files: []chat.File{{Name: chip.Title, Path: chip.Path}, chat.NewFile("/tmp/notes.txt")}}
	sent := holds.resolve("chat-1", attached)
	if len(sent.Snippets) != 1 || sent.Snippets[0].Text != "the words" || len(sent.Files) != 1 || sent.Files[0].Path != "/tmp/notes.txt" {
		t.Fatalf("sent = %+v; want the text as a snippet and the real file kept", sent)
	}
	if again := holds.resolve("chat-1", attached); len(again.Snippets) != 0 {
		t.Fatalf("a handle resolved twice = %+v; the hold ends when its message is sent", again)
	}
}

func TestARemovedChipSendsNothingOfItsText(t *testing.T) {
	var holds contextHolds
	holds.hold(chat.Snippet{Name: "Selected text", Text: "secret"})
	if sent := holds.resolve("chat-1", chat.Attachments{}); len(sent.Snippets) != 0 {
		t.Fatalf("sent = %+v; the user removed the chip", sent)
	}
}

func TestTheComposerSeedReachesTheHostsOwnChatViewAlone(t *testing.T) {
	p := &App{}
	p.contextHeld.seed("chat-1", contextSeed{images: []api.ChatImage{{Title: "Screenshot", DataURL: "data:image/jpeg;base64,AA"}}})
	live := api.ChatDetail{ChatSummary: api.ChatSummary{ID: "chat-1"}}
	p.contextHeld.attach(&live)
	if len(live.DraftImages) != 1 {
		t.Fatalf("live detail = %+v; want the seed", live)
	}
	shown := extensionChats{p: p}
	// Get is what every other extension reads; GetLive is the host's own view. Neither needs a chat store to be asked.
	if detail, ok := shown.Get("chat-1"); ok && len(detail.DraftImages) != 0 {
		t.Fatalf("an extension read the captured picture: %+v", detail)
	}
}

func TestHoldsAreBounded(t *testing.T) {
	var holds contextHolds
	first := holds.hold(chat.Snippet{Name: "first", Text: "a"})
	for range maxContextHolds {
		holds.hold(chat.Snippet{Name: "later", Text: "b"})
	}
	if sent := holds.resolve("c", chat.Attachments{Files: []chat.File{{Path: first.Path}}}); len(sent.Snippets) != 0 {
		t.Fatal("the oldest hold survived past the bound")
	}
}
