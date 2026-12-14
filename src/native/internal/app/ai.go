package app

import (
	"context"
	"log"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/commands"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/store"
)

// attachChats opens the chat service over the app's one store, so chats share its lease and its notices. The account's
// model routes are read in the background; the retention sweep is a host job.
func (p *App) attachChats() {
	if p.userStore == nil {
		log.Println("chats: unavailable, the store did not open")
		return
	}
	p.startBuilderLearning(p.userStore)
	p.chats = newChatService(p.userStore, p)
	p.builder = p.newBuilder()
	p.chats.RefreshModels()
}

// sweepAIConversations removes the conversations the retention window has passed. The chat store belongs to the UI
// thread, so the sweep runs there, and it does nothing while the palette is open, as the desktop app's sweep does.
func (p *App) sweepAIConversations(ctx context.Context) error {
	done := make(chan error, 1)
	p.onUI(func() {
		if p.Palette != nil && p.Palette.Visible() {
			done <- nil
			return
		}
		removed, err := p.chats.Expire()
		if len(removed) > 0 {
			log.Printf("chats: removed %d idle conversations", len(removed))
		}
		done <- err
	})
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// newChatService wires the chat service to the app: the account's client and sign-in, the UI thread, the spend-cap
// note and the builder's follow-up.
func newChatService(st *store.Store, p *App) *chat.Service {
	return chat.New(chat.Options{
		Store:        chat.OpenStore(st, searchClock),
		Clock:        searchClock,
		Client:       p.backendClient,
		Connected:    p.signedIn,
		Dispatch:     p.onUI,
		NoteError:    p.noteAIError,
		SystemPrompt: p.systemPromptFor,
		Preflight:    p.checkCompatibility,
		OnSettled:    p.chatSettled,
		Tools:        p.chatToolset(),
		BuilderTools: p.builderToolset,
		Engine:       p.chatEngine,
		OnRemoved:    p.removeExtensionOfChat,
		// Learning forgets a chat when its deletion is asked for, not when a busy turn later settles.
		OnDeleteRequested: p.removeBuilderLearning,
	})
}

// backendClient is the backend client of the active account, or nil when there is none.
func (p *App) backendClient() *backend.Client {
	if p.account == nil {
		return nil
	}
	return p.account.Client()
}

// noteAIError records a spend-cap refusal on the account, so the account view explains it too.
func (p *App) noteAIError(err error) {
	if p.account != nil {
		p.account.NoteError(err)
	}
}

// systemPromptFor is the instruction a chat starts with: a proofread command fixes text, and a conversation talks. A
// conversation that writes an extension also carries the builder's guide and the source of its extension.
func (p *App) systemPromptFor(c chat.Chat) string {
	if c.Kind == chat.KindProofread {
		return commands.FixSystemPrompt
	}
	if c.WritesExtension() && p.builder != nil {
		return chat.ConversationSystemPrompt + "\n\n" + p.builderPromptWithLearning(c)
	}
	return chat.ConversationSystemPrompt
}

// chatSettled runs after a chat's turn ends on the UI thread. The extension builder binds a conversation to the
// extension its turn wrote, and learns from the turns of a bound conversation.
func (p *App) chatSettled(id string, outcome chat.Outcome) {
	record, ok := p.chats.Chat(id)
	if !ok || record.Kind != chat.KindConversation {
		return
	}
	if p.builder != nil {
		p.builder.Settled(id, outcome)
	}
	if record, ok = p.chats.Chat(id); !ok || record.Extension == "" {
		return
	}
	p.captureBuilderLearning(record)
}

// drawReply draws a chat reply as Markdown with the app's reply options.
func (p *App) drawReply(src func() string, streaming bool) {
	replyMarkdown(src, streaming, &p.md)
}

// startedChatView starts a chat of kind, prompted when prompt is not empty and bound to extension when it is not empty,
// and returns the palette page that shows it. The page opens at once with the built-in's loading view, which fills in
// on a tick, so the caller never waits for the built-in on the UI thread.
func (p *App) startedChatView(kind, prompt, extension string) *palette.View {
	return p.startedChatViewWithDraft(kind, prompt, extension, "", false)
}

// builderComposerView is a new builder chat with draft waiting in its composer: the user still sends it.
func (p *App) builderComposerView(draft string) *palette.View {
	return p.startedChatViewWithDraft("builder", "", "", draft, false)
}

// startedChatViewWithDraft is startedChatView with draft in the composer of the chat it opens. typedByUser says the
// prompt is the text the human typed into the palette, so its turn is the user's.
func (p *App) startedChatViewWithDraft(kind, prompt, extension, draft string, typedByUser bool) *palette.View {
	deps := p.extensionViewDeps(p.extensionManager())
	id, err := (extensionChatPages{p: p}).Start(kind, prompt, extension, typedByUser)
	if err != nil {
		log.Println("chat: could not start a chat:", err)
		return extview.NewSession(deps, aichats.ID, api.ErrorView("AI Chat", "The chat store did not open. Restart Nevermind.")).Palette()
	}
	view := aichats.LoadingChatView(id)
	view.Chat.Draft = draft
	return extview.NewSession(deps, aichats.ID, view).Palette()
}

// askAI is the Tab page at the root: a conversation that starts with the query. Its first turn is the user's only when
// the human typed the query; text an extension put in the field, and they did not edit, starts a background turn.
func (p *App) askAI(q string, typed bool) *palette.View {
	return p.startedChatViewWithDraft("conversation", q, "", "", typed)
}
