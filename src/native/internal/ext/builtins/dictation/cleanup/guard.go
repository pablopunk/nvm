package cleanup

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	guardWord = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’][\p{L}]+)?`)
	digitRun  = regexp.MustCompile(`[0-9]+`)
	// correctionCue matches the phrases a speaker uses to take words back, after which a cleanup may drop most of
	// what came before, or change a number.
	correctionCue = regexp.MustCompile(`(?i)\b(?:scratch that|delete that|no wait|wait no|actually|i mean|sorry|make that|or rather|digo|perdón|perdon|mejor dicho|no espera)\b`)
	// numberWords are the spoken numbers a cleanup writes as digits, in the languages the prompt names.
	numberWords = wordSet("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen " +
		"fifteen sixteen seventeen eighteen nineteen twenty thirty forty fifty sixty seventy eighty ninety hundred " +
		"thousand million billion cero uno dos tres cuatro cinco seis siete ocho nueve diez " +
		"doce trece catorce quince veinte treinta cuarenta cincuenta sesenta setenta ochenta noventa cien ciento " +
		"mil millón millones")
)

// longShortTranscript is the length up to which a transcript may lose most of its words to a cleanup: a short one can
// be little more than a correction.
const longShortTranscript = 6

// rejection says why cleaned cannot replace original, or "" when it can. A model that answers the dictation, obeys
// it, translates it, cuts it down or changes its numbers is caught by the words and digits it adds or drops.
func rejection(original, cleaned string) string {
	if writtenWithoutSpaces(original) {
		if utf8.RuneCountInString(cleaned) > utf8.RuneCountInString(original)*3/2+8 {
			return "the cleaned text is much longer than the dictation"
		}
		return ""
	}
	heard, said := guardWords(original), guardWords(cleaned)
	if len(said) > len(heard)*3/2+4 {
		return "the cleaned text is much longer than the dictation"
	}
	corrected := correctionCue.MatchString(original)
	if !corrected && !anyNumberWord(heard) && !keepsTheDigits(original, cleaned) {
		return "the cleaned text changed a number"
	}
	// Spoken numbers come back as digits, so numbers count neither as added nor as dropped words.
	heard, said = withoutNumbers(heard), withoutNumbers(said)
	shared := sharedWords(heard, said)
	if len(said) > 0 && shared*2 < len(said) {
		return "the cleaned text is mostly words the speaker did not say"
	}
	if len(heard) > longShortTranscript && shared*2 < len(heard) && !corrected {
		return "the cleaned text dropped most of the dictation"
	}
	return ""
}

// keepsTheDigits says whether every run of digits in cleaned was dictated: one of the original's runs, a piece of all
// its digits joined (5 1 0 → 510) or zeros a time gains (2 pm → 2:00 PM).
func keepsTheDigits(original, cleaned string) bool {
	heard := digitRun.FindAllString(original, -1)
	joined := strings.Join(heard, "")
	for _, run := range digitRun.FindAllString(cleaned, -1) {
		if strings.Trim(run, "0") == "" || strings.Contains(joined, run) {
			continue
		}
		return false
	}
	return true
}

func guardWords(text string) []string {
	words := guardWord.FindAllString(strings.ToLower(text), -1)
	for i, word := range words {
		words[i] = strings.ReplaceAll(word, "’", "'")
	}
	return words
}

func isNumber(word string) bool {
	return numberWords[word] || strings.ContainsAny(word, "0123456789")
}

func anyNumberWord(words []string) bool {
	for _, word := range words {
		if numberWords[word] {
			return true
		}
	}
	return false
}

func withoutNumbers(words []string) []string {
	var kept []string
	for _, word := range words {
		if !isNumber(word) {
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
