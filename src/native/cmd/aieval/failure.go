package main

import (
	"errors"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
)

// evalFailure is why a turn failed, as typed status and code only: the server's own error text never reaches the output.
type evalFailure struct {
	Kind   string `json:"kind"`
	Status int    `json:"status,omitempty"`
	Code   string `json:"code,omitempty"`
}

var loopFailureKinds = map[error]string{
	agent.ErrStepLimit:       "step_limit",
	agent.ErrTurnDeadline:    "turn_deadline",
	agent.ErrTurnInterrupted: "turn_interrupted",
	chat.ErrEmptyReply:       "empty_reply",
}

func failureOf(err error) *evalFailure {
	var backendErr *backend.Error
	if errors.As(err, &backendErr) {
		return &evalFailure{Kind: string(backendErr.Kind), Status: backendErr.Status, Code: backendErr.Code}
	}
	for sentinel, kind := range loopFailureKinds {
		if errors.Is(err, sentinel) {
			return &evalFailure{Kind: kind}
		}
	}
	return &evalFailure{Kind: "other"}
}

func (f *evalFailure) String() string {
	if f == nil {
		return ""
	}
	text := f.Kind
	if f.Status != 0 {
		text += " " + strconv.Itoa(f.Status)
	}
	if f.Code != "" {
		text += " " + f.Code
	}
	return text
}
