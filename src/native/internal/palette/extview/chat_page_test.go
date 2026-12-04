package extview

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
)

// chatFixtureView is the dev chat view: a user turn with a picture, a reasoning block still streaming, a waiting tool
// row, and a notice. It is the shape the host draws in the goldens.
func chatFixtureView() api.View {
	return api.View{
		Kind:  api.ViewChat,
		Title: "Dev Chat",
		Chat: &api.ChatSpec{
			Placeholder: "Message AI",
			Tier:        api.ModelSmart,
			Submit:      &api.ActionRef{ID: "send"},
			Stop:        &api.ActionRef{ID: "stop"},
			OnTier:      &api.ActionRef{ID: "tier"},
			Messages: []api.ChatMessage{
				{Role: "system", Content: "Local fixture, no backend."},
				{Role: "user", Content: "What is in this picture?", Images: []api.ChatImage{{Title: "shot.png", DataURL: "data:image/png;base64,AAAA"}}},
				{Role: "assistant", Thinking: "Looking at the image.", Content: "A window.", Streaming: true},
				{Role: "assistant", Tool: &api.ChatTool{Name: "read_file", Status: "waiting", Result: "Allow reading shot.png?"}},
			},
		},
	}
}

// TestChatMessagesKeepTheirPartsAndStatus checks the mapping of each view message to a transcript entry.
func TestChatMessagesKeepTheirPartsAndStatus(t *testing.T) {
	now := time.Unix(100, 0)
	got := chatMessages(chatFixtureView().Chat.Messages, now)
	if len(got) != 4 {
		t.Fatalf("messages = %d, want 4", len(got))
	}
	if got[0].Author != chat.AuthorNotice || got[0].Notice == nil || got[0].Notice.Message == "" {
		t.Fatalf("system line = %+v, want a notice", got[0])
	}
	if got[1].Author != chat.AuthorUser || len(got[1].Images) != 1 || got[1].Images[0].MimeType != "image/png" || got[1].Images[0].Data != "AAAA" {
		t.Fatalf("user turn = %+v, want its picture split into type and data", got[1])
	}
	if got[2].Status != chat.StatusStreaming || got[2].Reasoning != "Looking at the image." || got[2].At != now {
		t.Fatalf("streaming reply = %+v, want streaming status and its reasoning", got[2])
	}
	if got[3].Author != chat.AuthorTool || got[3].Status != chat.StatusAwaiting || got[3].Tool == nil || got[3].Tool.Name != "read_file" {
		t.Fatalf("tool row = %+v, want a waiting tool", got[3])
	}
}

// TestChatTierMapsEmptyToSmart keeps the API's default: an empty tier is smart.
func TestChatTierMapsEmptyToSmart(t *testing.T) {
	if chatTier("") != chat.TierSmart || chatTier(api.ModelFast) != chat.TierFast || chatTier(api.ModelSmart) != chat.TierSmart {
		t.Fatalf("tier mapping is wrong")
	}
}

// TestChatSendRunsSubmitWithTheTypedText checks the composer's text reaches the view's submit handler as the message.
func TestChatSendRunsSubmitWithTheTypedText(t *testing.T) {
	var got api.Invocation
	deps := Deps{Invoke: func(_ string, in api.Invocation, _ func(api.Result, *api.Failure)) { got = in }}
	s := NewSession(deps, "acme.chat", chatFixtureView())
	s.chatSpec().Send(nil, "hello", chat.Attachments{}, func() {})
	if got.Ref.ID != "send" || got.Form["message"].Text != "hello" {
		t.Fatalf("submit = %+v, want send with the message", got)
	}
}

// TestChatTierKeepsTheHandlerArgs checks a tier change adds the chosen tier to the handler's args instead of replacing
// them, so the handler still knows which chat it changes.
func TestChatTierKeepsTheHandlerArgs(t *testing.T) {
	var got api.Invocation
	deps := Deps{Invoke: func(_ string, in api.Invocation, _ func(api.Result, *api.Failure)) { got = in }}
	view := chatFixtureView()
	view.Chat.OnTier = &api.ActionRef{ID: "tier", Args: map[string]string{"chatID": "chat-1"}}
	s := NewSession(deps, "acme.chat", view)
	s.chatSpec().ChooseTier(nil, chat.TierFast)
	if got.Ref.Args["chatID"] != "chat-1" || got.Ref.Args["tier"] != string(chat.TierFast) {
		t.Fatalf("tier args = %+v, want the chat id and the chosen tier", got.Ref.Args)
	}
	if len(view.Chat.OnTier.Args) != 1 {
		t.Fatalf("view args = %+v, want the view's handler left as it was", view.Chat.OnTier.Args)
	}
}

// TestChatSubmitCarriesTheAttachedPictures checks the pictures a message attaches reach the submit as data URLs.
func TestChatSubmitCarriesTheAttachedPictures(t *testing.T) {
	var got api.Invocation
	deps := Deps{Invoke: func(_ string, in api.Invocation, _ func(api.Result, *api.Failure)) { got = in }}
	s := NewSession(deps, "acme.chat", chatFixtureView())
	s.chatSpec().Send(nil, "look", chat.Attachments{Images: []chat.Image{{Name: "shot.png", MimeType: "image/png", Data: "AAAA"}}}, func() {})
	if len(got.Images) != 1 || got.Images[0].DataURL != "data:image/png;base64,AAAA" || got.Images[0].Title != "shot.png" {
		t.Fatalf("submit images = %+v, want the picture as a data URL", got.Images)
	}
}

// TestChatSideIsBuiltOnceAndFollowsTheView checks the side page of a chat view is one palette page across renders, and
// that a render with a new side view replaces its content rather than the page.
func TestChatSideIsBuiltOnceAndFollowsTheView(t *testing.T) {
	view := chatFixtureView()
	view.Chat.Side = &api.View{Kind: api.ViewList, Title: "Preview"}
	s := NewSession(Deps{}, "acme.chat", view)
	first := s.chatSpec().Side()
	if first == nil {
		t.Fatalf("side page is nil, want the view's side")
	}
	s.view.Chat.Side = &api.View{Kind: api.ViewList, Title: "Preview v2"}
	if again := s.chatSpec().Side(); again != first {
		t.Fatalf("side page changed identity between renders")
	}
	if s.chatSideSession.view.Title != "Preview v2" {
		t.Fatalf("side title = %q, want the returned side", s.chatSideSession.view.Title)
	}
}

// TestChatPrimaryKeyIsStopWhileAReplyStreams checks the footer offers Stop only while a reply streams.
// TestChatTitleFollowsTheRefreshedView: the host renames a chat the page already shows, as a refresh of an opened edit
// chat does, and the page's title shows the new name.
func TestChatTitleFollowsTheRefreshedView(t *testing.T) {
	s := NewSession(Deps{}, "acme.chat", chatFixtureView())
	page := s.chatPage()
	renamed := chatFixtureView()
	renamed.Title = "Tweak Clock journey"
	s.view = renamed
	if got := page.TitleFn(); got != "Tweak Clock journey" {
		t.Fatalf("page title = %q, want the refreshed title", got)
	}
}

func TestChatPrimaryKeyIsStopWhileAReplyStreams(t *testing.T) {
	s := NewSession(Deps{}, "acme.chat", chatFixtureView())
	page := s.chatPage()
	if page.Primary == nil || page.Primary().Title != "Stop" {
		t.Fatalf("primary while streaming is not Stop")
	}
	done := chatFixtureView()
	for i := range done.Chat.Messages {
		done.Chat.Messages[i].Streaming = false
	}
	s = NewSession(Deps{}, "acme.chat", done)
	if primary := s.chatPage().Primary(); primary != nil && primary.Title == "Stop" {
		t.Fatal("primary after the reply is still Stop")
	}
}

func TestChatSideRunsInTheExtensionItPreviews(t *testing.T) {
	view := chatFixtureView()
	view.Chat.Side = &api.View{Kind: api.ViewList, Title: "Preview"}
	view.Chat.SideExtension = "local.wallpapers"

	builtIn := NewSession(Deps{}, aichats.ID, view)
	builtIn.chatSpec().Side()
	if builtIn.chatSideSession.extID != "local.wallpapers" {
		t.Fatalf("a built-in's side runs in %q, want the previewed extension", builtIn.chatSideSession.extID)
	}

	other := NewSession(Deps{}, "acme.chat", view)
	other.chatSpec().Side()
	if other.chatSideSession.extID != "acme.chat" {
		t.Fatalf("an extension's side runs in %q, want its own extension", other.chatSideSession.extID)
	}
}

func TestChatExitNotifiesOnlyBuiltinChatReferences(t *testing.T) {
	var exits []string
	deps := Deps{ChatExited: func(id string) { exits = append(exits, id) }}
	view := aichats.LoadingChatView("builder-1")
	page := NewSession(deps, aichats.ID, view).Palette()
	page.OnHide()
	page.OnLeave()
	if len(exits) != 2 || exits[0] != "builder-1" || exits[1] != "builder-1" {
		t.Fatalf("exits: %v", exits)
	}
	other := NewSession(deps, "user.untrusted", view).Palette()
	if other.OnHide != nil {
		other.OnHide()
	}
	if other.OnLeave != nil {
		other.OnLeave()
	}
	if len(exits) != 2 {
		t.Fatalf("untrusted extension triggered exit: %v", exits)
	}
}
