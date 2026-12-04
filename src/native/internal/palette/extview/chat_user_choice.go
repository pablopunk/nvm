package extview

import "github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"

// offersUsersOwnChatChoice reports whether the page's actions are the built-in chat page's own menu, the trusted entry
// point where the user chooses Ask Again or Retry by hand. Another extension's chat actions, and any follow-up an
// action returns (runFollowUp), are background.
func (s *Session) offersUsersOwnChatChoice() bool {
	return s.extID == aichats.ID
}
