// Package cleanup turns a dictation transcript into the text the user meant. Hesitations go first, without a model,
// in no time. Then the fast model removes the remaining fillers, applies the speaker's self-corrections and fixes
// punctuation and misheard terms, with the custom dictionary and the words read from the screen. An answer that
// does not look like the dictation, a failure or a model past Timeout leaves the tidied transcript.
package cleanup

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Timeout is how long the model may take before the tidied transcript is pasted instead. A healthy fast route answers
// a dictation in about a second end to end; past three, waiting costs more than the cleanup is worth.
const Timeout = 3 * time.Second

// shortTranscriptWords is the length up to which a tidied transcript may skip the model: so few words have nothing for
// it to correct that the speech engine did not, and they paste at once.
const shortTranscriptWords = 3

// shortWorkCue finds what the model still has to do in a few words: a correction, where even a bare "no" takes words
// back ("Tuesday, no, Wednesday"), a spoken line break, or an "um" that only the context tells from a word.
var shortWorkCue = regexp.MustCompile(`(?i)\b(?:no|not|um|new line|new paragraph|nueva línea|nuevo párrafo)\b`)

// NeedsModel says whether the transcript goes to the model, which the caller learns before it waits for the screen
// words. A short dictation skips it unless it takes words back, breaks a line, may name a dictionary term, or is
// written in a script without spaces between words, where a word count says nothing.
func NeedsModel(transcript string, dictionary []string) bool {
	return needsModel(strings.TrimSpace(Tidy(transcript)), dictionary)
}

func needsModel(tidied string, dictionary []string) bool {
	switch {
	case tidied == "":
		return false
	case len(strings.Fields(tidied)) > shortTranscriptWords, len(dictionary) > 0, writtenWithoutSpaces(tidied):
		return true
	}
	return correctionCue.MatchString(tidied) || shortWorkCue.MatchString(tidied)
}

// writtenWithoutSpaces says whether text uses a script that does not separate its words with spaces.
func writtenWithoutSpaces(text string) bool {
	for _, r := range text {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar) {
			return true
		}
	}
	return false
}

// ErrTimeout is the failure reported when the model does not answer within Timeout.
var ErrTimeout = errors.New("AI cleanup exceeded 3 seconds")

// Completer answers one system and user prompt on the fast model.
type Completer func(ctx context.Context, system, user string) (string, error)

// Request is one transcript to clean and the terms it may use. Consent, when set, reports whether the user still
// allows the cleanup and the screen words; it is asked right before the request leaves, so an opt-in turned off
// while the dictation stopped applies to it.
type Request struct {
	Transcript string
	Terms      Terms
	Consent    func() (clean, screen bool)
}

// Outcome says how a transcript was cleaned, for the dictation's timing log.
type Outcome string

const (
	// OutcomeCleaned is a transcript the model cleaned.
	OutcomeCleaned Outcome = "cleaned"
	// OutcomeShort is a transcript too short for the model, only tidied.
	OutcomeShort Outcome = "short"
	// OutcomeFailed is a transcript only tidied because the model failed, timed out or answered something else.
	OutcomeFailed Outcome = "failed"
	// OutcomeWithdrawn is a transcript pasted as heard because the user turned the cleanup off while it stopped.
	OutcomeWithdrawn Outcome = "withdrawn"
)

// Result is the text to paste and how it was made.
type Result struct {
	Text    string
	Outcome Outcome
}

// Clean returns the cleaned transcript, or the tidied one when the model fails, answers nothing, answers something
// that is not the dictation or runs past Timeout. warn receives the reason.
func Clean(ctx context.Context, complete Completer, request Request, warn func(error)) Result {
	return cleanWithin(ctx, Timeout, complete, request, warn)
}

// cleanWithin is Clean with the deadline as a parameter, so tests need not wait for the real one.
func cleanWithin(ctx context.Context, timeout time.Duration, complete Completer, request Request, warn func(error)) Result {
	tidied := strings.TrimSpace(Tidy(request.Transcript))
	if tidied == "" {
		return Result{Text: strings.TrimSpace(request.Transcript), Outcome: OutcomeShort}
	}
	if !needsModel(tidied, request.Terms.Dictionary) {
		return Result{Text: tidied, Outcome: OutcomeShort}
	}
	terms, allowed := consentedTerms(request)
	if !allowed {
		return Result{Text: request.Transcript, Outcome: OutcomeWithdrawn}
	}
	prompt := Prompt(tidied, terms)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	answer := make(chan completion, 1)
	go func() {
		text, err := complete(ctx, System, prompt)
		answer <- completion{text: text, err: err}
	}()
	select {
	case result := <-answer:
		return cleanedOrTidied(result, tidied, terms, warn)
	case <-ctx.Done():
		report(warn, ErrTimeout)
		return Result{Text: tidied, Outcome: OutcomeFailed}
	}
}

// completion is the model's answer, or the failure that ended it.
type completion struct {
	text string
	err  error
}

// consentedTerms asks the request's consent: allowed is false when the cleanup was turned off, and the screen words
// leave the terms when Use Screen Text was.
func consentedTerms(request Request) (terms Terms, allowed bool) {
	terms = request.Terms
	if request.Consent == nil {
		return terms, true
	}
	clean, screen := request.Consent()
	if !screen {
		terms.Screen = nil
	}
	return terms, clean
}

func cleanedOrTidied(result completion, tidied string, terms Terms, warn func(error)) Result {
	if result.err != nil {
		report(warn, result.err)
		return Result{Text: tidied, Outcome: OutcomeFailed}
	}
	cleaned := unquoted(strings.TrimSpace(result.text))
	if cleaned == "" {
		return Result{Text: tidied, Outcome: OutcomeFailed}
	}
	if reason := rejection(tidied, cleaned, terms); reason != "" {
		report(warn, errors.New(reason))
		return Result{Text: tidied, Outcome: OutcomeFailed}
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
