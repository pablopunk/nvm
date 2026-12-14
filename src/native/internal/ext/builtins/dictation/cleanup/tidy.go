package cleanup

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// wordOrGap splits a transcript into words and the text between them. A word keeps its apostrophes and hyphens,
	// so "uh-huh" and "umbrella" are never read as fillers.
	wordOrGap = regexp.MustCompile(`[\p{L}\p{N}'’-]+|[^\p{L}\p{N}'’-]+`)
	// hesitation matches the sounds speech engines write down for a pause: um, uh, uhm, erm, hmm, mmm and their
	// stretched spellings. None of them is a word in a language the engines transcribe, except "um", which is
	// Portuguese for "one" and is kept for Portuguese. "mm" stays: it is millimetres.
	hesitation = regexp.MustCompile(`^(?:u+m+|u+h+|u+h+m+|e+r+m+|e+h+m+|h+m+|m{3,})$`)
)

// gapEdge is what a removed filler takes with it from the gaps around it: its commas, ellipses and spaces.
const gapEdge = ",… \t"

// Tidy removes the hesitations from transcript without a model, closing up the commas and spaces around each and
// capitalizing the word that then starts a sentence. It is instant, so it runs before the model, and its text is the
// one pasted when the model fails. language is the dictation's language setting; "" or "auto" is any language.
func Tidy(transcript, language string) string {
	parts := splitWords(transcript)
	for i := 0; i < len(parts); i++ {
		if !parts[i].word || !isHesitation(parts[i].text, language) {
			continue
		}
		start, end := i, i+1
		before, after := "", ""
		if start > 0 {
			start--
			before = parts[start].text
		}
		if end < len(parts) && !parts[end].word {
			after = parts[end].text
			end++
		}
		gap, capitalize := closeGap(before, after, start > 0, end < len(parts))
		parts = append(parts[:start], append([]part{{text: gap}}, parts[end:]...)...)
		if capitalize && start+1 < len(parts) {
			parts[start+1].text = capitalized(parts[start+1].text)
		}
		i = start
	}
	var text strings.Builder
	for _, p := range parts {
		text.WriteString(p.text)
	}
	return text.String()
}

// part is a word of the transcript or the gap between two words.
type part struct {
	text string
	word bool
}

func splitWords(transcript string) []part {
	var parts []part
	for _, piece := range wordOrGap.FindAllString(transcript, -1) {
		first, _ := utf8.DecodeRuneInString(piece)
		parts = append(parts, part{text: piece, word: unicode.IsLetter(first) || unicode.IsDigit(first) || strings.ContainsRune("'’-", first)})
	}
	return parts
}

func isHesitation(word, language string) bool {
	lower := strings.ToLower(word)
	if lower == "um" && strings.HasPrefix(strings.ToLower(language), "pt") {
		return false
	}
	return hesitation.MatchString(lower)
}

// closeGap joins the gaps on both sides of a removed filler into one. The punctuation that ends a sentence survives;
// the filler's own commas do not. capitalize says whether the next word now starts a sentence.
func closeGap(before, after string, wordBefore, wordAfter bool) (gap string, capitalize bool) {
	kept := strings.TrimRight(before, gapEdge)
	if kept == "" {
		kept = strings.TrimLeft(strings.TrimPrefix(strings.TrimLeft(after, gapEdge), "..."), gapEdge)
	}
	switch {
	case !wordBefore:
		return "", wordAfter
	case !wordAfter:
		return strings.TrimRight(kept, " \t"), false
	}
	if !strings.HasSuffix(kept, " ") && !strings.HasSuffix(kept, "\n") {
		kept += " "
	}
	trimmed := strings.TrimSpace(kept)
	return kept, strings.Contains(kept, "\n") || strings.HasSuffix(trimmed, ".") || strings.HasSuffix(trimmed, "?") || strings.HasSuffix(trimmed, "!")
}

func capitalized(word string) string {
	first, size := utf8.DecodeRuneInString(word)
	return string(unicode.ToUpper(first)) + word[size:]
}
