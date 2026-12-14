// Package cleanup turns a dictation transcript into the text the user meant. The fast model removes fillers, applies
// the speaker's self-corrections and fixes punctuation and misheard terms, with the custom dictionary and the words
// read from the screen. Nothing is deleted without the model: an answer that does not look like the dictation, a
// failure or a model past Timeout leaves the transcript as heard.
package cleanup

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Timeout is how long the model may take before the transcript as heard is pasted instead. A healthy fast route answers
// a dictation in about a second end to end; past three, waiting costs more than the cleanup is worth.
const Timeout = 3 * time.Second

// ErrTimeout is the failure reported when the model does not answer within Timeout.
var ErrTimeout = errors.New("AI cleanup exceeded 3 seconds")

// Completer answers one system and user prompt on the fast model.
type Completer func(ctx context.Context, system, user string) (string, error)

// Request is one transcript to clean and the terms it may use. The caller decides what it may send before it asks:
// the opt-ins are settled once, when the transcript is ready, and the request carries only what they allow.
type Request struct {
	Transcript string
	Terms      Terms
}

// Outcome says how a transcript was cleaned, for the dictation's timing log.
type Outcome string

const (
	// OutcomeCleaned is a transcript the model cleaned.
	OutcomeCleaned Outcome = "cleaned"
	// OutcomeFailed is a transcript pasted as heard because the model failed, timed out or answered something else.
	OutcomeFailed Outcome = "failed"
)

// Result is the text to paste and how it was made.
type Result struct {
	Text    string
	Outcome Outcome
}

// Clean returns the cleaned transcript, or the one heard when the model fails, answers nothing, answers something
// that is not the dictation or runs past Timeout. warn receives the reason.
func Clean(ctx context.Context, complete Completer, request Request, warn func(error)) Result {
	return cleanWithin(ctx, Timeout, complete, request, warn)
}

// cleanWithin is Clean with the deadline as a parameter, so tests need not wait for the real one.
func cleanWithin(ctx context.Context, timeout time.Duration, complete Completer, request Request, warn func(error)) Result {
	heard := strings.TrimSpace(request.Transcript)
	if heard == "" {
		return Result{Text: heard, Outcome: OutcomeCleaned}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	answer := make(chan completion, 1)
	go func() { answer <- completionWithin(ctx, complete, Prompt(heard, request.Terms)) }()
	select {
	case result := <-answer:
		if ctx.Err() == nil {
			return cleanedOrHeard(result, heard, request.Terms, warn)
		}
	case <-ctx.Done():
	}
	report(warn, ErrTimeout)
	return Result{Text: heard, Outcome: OutcomeFailed}
}

// completionWithin asks the model unless the deadline has passed, when the transcript is pasted as heard already.
func completionWithin(ctx context.Context, complete Completer, prompt string) completion {
	if err := ctx.Err(); err != nil {
		return completion{err: err}
	}
	text, err := complete(ctx, System, prompt)
	return completion{text: text, err: err}
}

// completion is the model's answer, or the failure that ended it.
type completion struct {
	text string
	err  error
}

func cleanedOrHeard(result completion, heard string, terms Terms, warn func(error)) Result {
	if result.err != nil {
		report(warn, result.err)
		return Result{Text: heard, Outcome: OutcomeFailed}
	}
	cleaned := unquoted(strings.TrimSpace(result.text))
	if cleaned == "" {
		return Result{Text: heard, Outcome: OutcomeFailed}
	}
	if reason := rejection(heard, cleaned, terms); reason != "" {
		report(warn, errors.New(reason))
		return Result{Text: heard, Outcome: OutcomeFailed}
	}
	return Result{Text: cleaned, Outcome: OutcomeCleaned}
}

// unquoted drops the quotation marks a model copies from the examples around its whole answer.
func unquoted(text string) string {
	for _, pair := range [][2]string{{`"`, `"`}, {"“", "”"}} {
		if len(text) > len(pair[0])+len(pair[1]) && strings.HasPrefix(text, pair[0]) && strings.HasSuffix(text, pair[1]) &&
			!strings.Contains(text[len(pair[0]):len(text)-len(pair[1])], pair[0]) {
			return text[len(pair[0]) : len(text)-len(pair[1])]
		}
	}
	return text
}

func report(warn func(error), err error) {
	if warn != nil {
		warn(err)
	}
}
