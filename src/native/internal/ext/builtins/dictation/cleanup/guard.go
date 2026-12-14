package cleanup

import (
	"regexp"
	"strings"
)

var (
	guardWord = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’][\p{L}]+)?`)
	// correctionCue matches the phrases a speaker uses to take words back, after which a cleanup may drop most of
	// what came before.
	correctionCue = regexp.MustCompile(`(?i)\b(?:scratch that|delete that|no wait|wait no|actually|i mean|sorry|make that|or rather|digo|perdón|perdon|mejor dicho|no espera)\b`)
)

// longShortTranscript is the length up to which a transcript may lose most of its words to a cleanup: a short one can
// be little more than a correction.
const longShortTranscript = 6

// rejection says why cleaned cannot replace original, or "" when it can. A model that answers the dictation, obeys
// it, translates it or cuts it down is caught by the words it adds or drops.
func rejection(original, cleaned string) string {
	heard, said := guardWords(original), guardWords(cleaned)
	if len(said) > len(heard)*3/2+4 {
		return "the cleaned text is much longer than the dictation"
	}
	// Spoken numbers come back as digits, so numbers count neither as added nor as dropped words.
	heard, said = withoutNumbers(heard), withoutNumbers(said)
	shared := sharedWords(heard, said)
	if len(said) > 0 && shared*2 < len(said) {
		return "the cleaned text is mostly words the speaker did not say"
	}
	if len(heard) > longShortTranscript && shared*2 < len(heard) && !correctionCue.MatchString(original) {
		return "the cleaned text dropped most of the dictation"
	}
	return ""
}

func guardWords(text string) []string {
	words := guardWord.FindAllString(strings.ToLower(text), -1)
	for i, word := range words {
		words[i] = strings.ReplaceAll(word, "’", "'")
	}
	return words
}

func withoutNumbers(words []string) []string {
	var kept []string
	for _, word := range words {
		if !strings.ContainsAny(word, "0123456789") {
			kept = append(kept, word)
		}
	}
	return kept
}

// sharedWords counts the words of said that heard has, each heard word matching once.
func sharedWords(heard, said []string) int {
	left := map[string]int{}
	for _, word := range heard {
		left[word]++
	}
	shared := 0
	for _, word := range said {
		if left[word] > 0 {
			left[word]--
			shared++
		}
	}
	return shared
}
