package chat

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// Approval names the one question the user answers: the chat, the turn that asked, the call and the token the host
// issued for this question. The host takes it from the row the transcript shows, and an answer whose question no
// longer waits, or is not the same question any more, is refused.
type Approval struct {
	ChatID string
	Turn   uint64
	CallID string
	// Token is unique to one question and never reused, so an Allow built for an earlier question never answers a later
	// one, even one with the same turn and call ID.
	Token string
	// Scope is the lasting answer an Approve gives, one the question offered; empty allows once.
	Scope string
	// Offered are the lasting answers the question offers, as PendingApproval reports them.
	Offered []string
}

// PendingApproval is the question the chat with id waits on, and whether one waits.
func (s *Service) PendingApproval(id string) (Approval, bool) {
	r, ok := s.runs[id]
	if !ok || r.pending == "" {
		return Approval{}, false
	}
	return Approval{ChatID: id, Turn: r.number, CallID: r.pending, Token: r.pendingToken, Offered: append([]string(nil), r.pendingScopes...)}, true
}

// Approve allows exactly the question approval names. It refuses with ErrNothingToDecide when that question no longer
// waits, so an allow the user gave one question never runs another.
// An approval with a Scope the question did not offer is refused and nothing runs.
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

// sameQuestion reports whether approval names the question pending, whatever scope it answers with.
func sameQuestion(pending, approval Approval) bool {
	return pending.ChatID == approval.ChatID && pending.Turn == approval.Turn && pending.CallID == approval.CallID &&
		pending.Token == approval.Token
}

func (s *Service) answer(approval Approval, allow bool) error {
	pending, ok := s.PendingApproval(approval.ChatID)
	if !ok || approval.CallID == "" || approval.Token == "" || !sameQuestion(pending, approval) {
		return ErrNothingToDecide
	}
	r := s.runs[approval.ChatID]
	if !r.turn.DecideAnswer(approval.CallID, agent.Answer{Allowed: allow, Scope: agent.AnswerScope(approval.Scope)}) {
		return ErrNothingToDecide
	}
	r.awaitNothing()
	if allow {
		s.setToolStatus(approval.ChatID, approval.CallID, StatusRunning, "")
	}
	return nil
}

// awaitQuestion records that the call callID now waits for the user, under a token issued for this question alone, and
// puts the token on the row that shows the question.
func (s *Service) awaitQuestion(id string, r *run, callID string, scopes []agent.AnswerScope) {
	s.approvals++
	r.pending, r.pendingToken = callID, strconv.FormatUint(s.approvals, 10)+"-"+randomTokenPart()
	r.pendingScopes = scopeNames(scopes)
	_ = s.mutate(id, func(c *Chat) {
		if index := toolIndex(c, callID); index >= 0 {
			run := *c.Messages[index].Tool
			run.ApprovalToken = r.pendingToken
			run.AllowScopes = r.pendingScopes
			c.Messages[index].Tool = &run
			c.Messages[index].Status = StatusAwaiting
		}
	})
}

// awaitNothing records that no question of the run waits any more.
func (r *run) awaitNothing() {
	r.pending, r.pendingToken, r.pendingScopes = "", "", nil
}

// randomTokenPart makes a token unguessable as well as unique.
func randomTokenPart() string {
	var bytes [12]byte
	_, _ = rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}

func scopeNames(scopes []agent.AnswerScope) []string {
	names := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		names = append(names, string(scope))
	}
	return names
}
