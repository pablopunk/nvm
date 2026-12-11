package chat

import "time"

// RetentionWindow is how long an idle conversation is kept. The desktop app expires conversations the same way.
const RetentionWindow = 24 * time.Hour

// removableIDs returns the ids retention removes: every chat with no message, and each conversation whose last change
// is at or before the retention cutoff. A conversation bound to an extension is removed only when it is empty, since
// removing it removes the extension.
func removableIDs(chats []Chat, now time.Time) []string {
	cutoff := now.Add(-RetentionWindow)
	var ids []string
	for _, chat := range chats {
		idle := chat.Kind == KindConversation && chat.Extension == "" && !chat.UpdatedAt.After(cutoff)
		if idle || isEmpty(chat) {
			ids = append(ids, chat.ID)
		}
	}
	return ids
}
