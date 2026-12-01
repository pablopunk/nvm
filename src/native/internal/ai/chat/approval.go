package chat

// Approval names the one tool call the user answers: the chat, the turn that asked and the call. The host takes it from
// the call the transcript shows, and an answer whose call no longer waits, or waits in another turn, is refused.
type Approval struct {
	ChatID string
	Turn   uint64
	CallID string
}

// Awaiting reports whether a tool call of the chat waits for the user's answer.
func (s *Service) Awaiting(id string) bool {
	r, ok := s.runs[id]
	return ok && r.pending != ""
}

// PendingApproval is the call the chat with id waits on, and whether one waits.
func (s *Service) PendingApproval(id string) (Approval, bool) {
	r, ok := s.runs[id]
	if !ok || r.pending == "" {
		return Approval{}, false
	}
	return Approval{ChatID: id, Turn: r.number, CallID: r.pending}, true
}

// Approve allows exactly the call approval names. It refuses with ErrNothingToDecide when that call no longer waits, so
// an allow the user gave one call never runs another.
func (s *Service) Approve(approval Approval) error {
	return s.answer(approval, true)
}

// Refuse tells the model the user said no to the waiting call callID of the chat with id. It refuses with
// ErrNothingToDecide when that call does not wait.
func (s *Service) Refuse(id, callID string) error {
	pending, ok := s.PendingApproval(id)
	if !ok || callID == "" || pending.CallID != callID {
		return ErrNothingToDecide
	}
	return s.answer(pending, false)
}

func (s *Service) answer(approval Approval, allow bool) error {
	pending, ok := s.PendingApproval(approval.ChatID)
	if !ok || approval.CallID == "" || pending != approval {
		return ErrNothingToDecide
	}
	r := s.runs[approval.ChatID]
	if !r.turn.Decide(approval.CallID, allow) {
		return ErrNothingToDecide
	}
	r.pending = ""
	if allow {
		s.setToolStatus(approval.ChatID, approval.CallID, StatusRunning, "")
	}
	return nil
}
