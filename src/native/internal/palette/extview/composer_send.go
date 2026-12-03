package extview

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
)

// markComposerSend marks the chat send that answers a submit of the built-in chat composer as the human's own text, so
// its turn is the user's. It marks only a New or Continue of the built-in chats extension whose text is exactly the
// text the human submitted; any other extension's chat action, and any other text, stays background.
func markComposerSend(extID string, submitted api.Invocation, result *api.Result) {
	next := result.Next
	if extID != aichats.ID || next == nil || next.Kind != api.ActionChat || next.Chat == nil {
		return
	}
	typed := submitted.Form["message"].Text
	sent := map[string]string{api.ChatContinue: next.Chat.Message, api.ChatNew: next.Chat.Prompt}[next.Op]
	if typed == "" || sent != typed {
		return
	}
	marked := *next.Chat
	marked.TypedByUser = true
	action := *next
	action.Chat = &marked
	result.Next = &action
}
