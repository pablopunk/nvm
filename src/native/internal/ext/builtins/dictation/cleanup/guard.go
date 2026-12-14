package cleanup

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	guardWord = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’][\p{L}]+)?`)
	// correctionCue matches the words a speaker uses to take words back, after which a cleanup may drop most of what
	// came before. A bare "no" counts: "send it to John, no, to Maria" takes John back.
	correctionCue = regexp.MustCompile(`(?i)\b(?:no|scratch that|delete that|actually|i mean|sorry|make that|or rather|digo|perdón|perdon|mejor dicho)\b`)
	// numberWords are the spoken numbers a cleanup writes as digits, in the languages the prompt names.
	numberWords = wordSet("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen " +
		"fifteen sixteen seventeen eighteen nineteen twenty thirty forty fifty sixty seventy eighty ninety hundred " +
		"thousand million billion cero uno dos tres cuatro cinco seis siete ocho nueve diez " +
		"doce trece catorce quince veinte treinta cuarenta cincuenta sesenta setenta ochenta noventa cien ciento " +
		"mil millón millones")
	// compoundNumberWord matches the Spanish cardinals written as one word: dieciséis, veintidós, trescientos.
	compoundNumberWord = regexp.MustCompile(`^(?:dieci|veinti)\p{L}+$|^(?:dos|tres|cuatro|seis|sete|ocho|nove)cient[oa]s$|^quinient[oa]s$`)
)

// longShortTranscript is the length up to which a transcript may lose most of its words to a cleanup: a short one can
// be little more than a correction.
const longShortTranscript = 6

// rejection says why cleaned cannot replace original, or "" when it can. It catches a model that answers the
// dictation, obeys it, translates it or cuts it down, by the words it adds or drops. The terms the prompt showed count
// as dictated, since the cleanup writes them for the words the engine misheard; they cannot hide an answer, which
// still drops most of what was said or runs much longer. It does not check that a fix is right: that is the prompt's
// job.
func rejection(original, cleaned string, terms Terms) string {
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
	// Spoken numbers come back as digits, so numbers count neither as added nor as dropped words.
	heard, said = withoutNumbers(heard), withoutNumbers(said)
	shared := sharedWords(append(heard, promptedWords(terms)...), said)
	if len(said) > 0 && shared*2 < len(said) {
		return "the cleaned text is mostly words the speaker did not say"
	}
	if len(heard) > longShortTranscript && sharedWords(heard, said)*2 < len(heard) && !correctionCue.MatchString(original) {
		return "the cleaned text dropped most of the dictation"
	}
	return ""
}

// promptedWords are the words of the terms the prompt showed the model.
func promptedWords(terms Terms) []string {
	dictionary, screen := terms.inPrompt()
	var words []string
	for _, term := range append(dictionary, screen...) {
		words = append(words, guardWords(term)...)
	}
	return words
}

func guardWords(text string) []string {
	words := guardWord.FindAllString(strings.ToLower(text), -1)
	for i, word := range words {
		words[i] = strings.ReplaceAll(word, "’", "'")
	}
	return words
}

func isNumber(word string) bool {
	return numberWords[word] || compoundNumberWord.MatchString(word) || strings.ContainsAny(word, "0123456789")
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

// writtenWithoutSpaces says whether text uses a script that does not separate its words with spaces.
func writtenWithoutSpaces(text string) bool {
	for _, r := range text {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar) {
			return true
		}
	}
	return false
}
