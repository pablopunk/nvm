package aichat

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/search"
)

// answeringGapSpec is a turn between a tool call and its row: the transcript shows only the reply that asked, and the
// host says the turn still answers.
func answeringGapSpec(sent *[]string, stopped *bool) ExtensionChatSpec {
	return ExtensionChatSpec{
		Messages: []chat.Message{
			{Author: chat.AuthorUser, Text: "what does my selected text say"},
			{Author: chat.AuthorAssistant, Status: chat.StatusComplete},
		},
		Answering: true,
		Send:      func(_ search.Host, text string, _ chat.Attachments, _ func()) { *sent = append(*sent, text) },
		Stop:      func(search.Host) { *stopped = true },
	}
}

// While the turn answers between a call and its row, the footer offers Stop and Enter keeps the draft: a send then
// failed with a busy chat after the composer had cleared what the user typed.
func TestTheComposerWaitsWhileTheTurnAnswersBeforeTheToolRow(t *testing.T) {
	var sent []string
	stopped := false
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(answeringGapSpec(&sent, &stopped))
	x.draft.Set("and the next one?")
	if hint := x.primaryKey(); hint == nil || hint.Title != "Stop" {
		t.Fatalf("the footer offers %+v; want Stop", hint)
	}
	x.footerPrimary()
	if x.send(x.draft.Peek()) || len(sent) != 0 || x.draft.Peek() != "and the next one?" || !stopped {
		t.Fatalf("sent %q, draft %q, stopped %v; want no send, the draft kept and Stop run", sent, x.draft.Peek(), stopped)
	}
}

// Once the question waits, the answering turn offers Allow again, as a turn the host did not mark answering does.
func TestAnAnsweringTurnStillOffersAllowForItsQuestion(t *testing.T) {
	var sent, allowed []string
	spec := awaitingToolSpec(&sent, &allowed)
	spec.Answering = true
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(spec)
	if hint := x.primaryKey(); hint == nil || hint.Title != allowTitle {
		t.Fatalf("the footer offers %+v; want Allow", hint)
	}
	if !x.canAllow() {
		t.Fatal("the waiting question offers no Allow")
	}
}

// A draft typed while the call prepares stays when the question appears and Enter is pressed: the turn still runs, so
// the footer offers Allow, not Send, and Enter sends nothing.
func TestADraftTypedWhileTheCallPreparesStaysWhenTheQuestionAppears(t *testing.T) {
	var sent, allowed []string
	spec := awaitingToolSpec(&sent, &allowed)
	spec.Answering = true
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(spec)
	x.draft.Set("and the next one?")
	if hint := x.primaryKey(); hint == nil || hint.Title != allowTitle {
		t.Fatalf("the footer offers %+v over a draft while the question waits; want Allow", hint)
	}
	if x.send(x.draft.Peek()) || len(sent) != 0 || x.draft.Peek() != "and the next one?" {
		t.Fatalf("sent %q, draft %q; want no send and the draft kept", sent, x.draft.Peek())
	}
}

// A message the owner could not send comes back to the composer with its pictures.
func TestAMessageTheOwnerCouldNotSendComesBack(t *testing.T) {
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(ExtensionChatSpec{Send: func(_ search.Host, _ string, _ chat.Attachments, failed func()) { failed() }})
	picture := chat.Image{Name: "shot.png", MimeType: "image/png", Data: "AA=="}
	x.draft.Set("describe it")
	x.attached.Set(chat.Attachments{Images: []chat.Image{picture}})
	x.send(x.draft.Peek())
	if x.draft.Peek() != "describe it" || len(x.attached.Peek().Images) != 1 {
		t.Fatalf("draft %q, %d pictures after a failed send; want both kept", x.draft.Peek(), len(x.attached.Peek().Images))
	}
}
