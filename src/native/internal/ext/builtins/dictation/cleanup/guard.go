package cleanup

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	guardWord = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’][\p{L}]+)?`)
	// questionStart recognizes English question openings even when transcription omits the question mark.
	questionStart = regexp.MustCompile(`(?i)^\s*(?:how|what|when|where|which|who|why)\s`)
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
// dictation, obeys it, translates it or cuts it down. A cleanup removes words and fixes a few; an answer brings its
// own. So the cleaned text may add only a few words the speaker did not say, a dictated question stays a question,
// and a long dictation keeps most of its text unless the speaker took words back. The terms the prompt showed count
// as dictated, since the cleanup writes them for the words the engine misheard. Scripts without spaces are compared
// character by character. It does not check that a fix is right: that is the prompt's job.
func rejection(original, cleaned string, terms Terms) string {
	if isQuestion(original) && !isQuestion(cleaned) {
		return "the dictated question came back as something else"
	}
	heard, said := guardWords(original), guardWords(cleaned)
	if len(said) > len(heard)*3/2+4 {
		return "the cleaned text is much longer than the dictation"
	}
	// Spoken numbers come back as digits, so numbers count neither as added nor as dropped words.
	saidWords := withoutNumbers(said)
	if len(said) > 0 && len(saidWords) == 0 && questionStart.MatchString(original) {
		return "the dictated question came back as a number"
	}
	heard, said = withoutNumbers(heard), saidWords
	kept, added := compared(append(heard, promptedWords(terms)...), said)
	if added > max(1, len(said)/4) {
		return "the cleaned text has words the speaker did not say"
	}
	if len(heard) > 1 && len(kept) == 0 && added > 0 {
		return "the cleaned text replaced every word of the dictation"
	}
	if len(heard) > longShortTranscript && letters(kept)*2 < letters(heard) && !correctionCue.MatchString(original) {
		return "the cleaned text dropped most of the dictation"
	}
	return ""
}

// compared splits said into the words dictated holds, each dictated word matching once, and the count of the rest.
func compared(dictated, said []string) (kept []string, added int) {
	left := map[string]int{}
	for _, word := range dictated {
		left[word]++
	}
	for _, word := range said {
		if left[word] > 0 {
			left[word]--
			kept = append(kept, word)
		} else {
			added++
		}
	}
	return kept, added
}

func letters(words []string) int {
	count := 0
	for _, word := range words {
		count += utf8.RuneCountInString(word)
	}
	return count
}

// isQuestion says whether text ends with a question mark, past closing quotes and brackets.
func isQuestion(text string) bool {
	trimmed := strings.TrimRightFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.In(r, unicode.Pe, unicode.Pf) || r == '"' || r == '\''
	})
	return strings.HasSuffix(trimmed, "?") || strings.HasSuffix(trimmed, "？")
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

// guardWords are the words of text the guard compares, lower case. A run of a script without spaces counts each
// character as a word.
func guardWords(text string) []string {
	var words []string
	for _, word := range guardWord.FindAllString(strings.ToLower(text), -1) {
		if !writtenWithoutSpaces(word) {
			words = append(words, strings.ReplaceAll(word, "’", "'"))
			continue
		}
		for _, r := range word {
			words = append(words, string(r))
		}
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

// writtenWithoutSpaces says whether text uses a script that does not separate its words with spaces.
func writtenWithoutSpaces(text string) bool {
	for _, r := range text {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar) {
			return true
		}
	}
	return false
}
