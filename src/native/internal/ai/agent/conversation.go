package agent

import "context"

type conversationKey struct{}

// WithConversation returns ctx carrying the id of the conversation a turn belongs to, such as a chat's id. A tool reads
// it to keep an answer the user gave "for this chat" to that conversation.
func WithConversation(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, conversationKey{}, id)
}

// ConversationFrom returns the id of the running turn's conversation, or "" outside one.
func ConversationFrom(ctx context.Context) string {
	id, _ := ctx.Value(conversationKey{}).(string)
	return id
}
