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
	// stretched spellings. "mm" stays: it is millimetres.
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
		if !parts[i].word || !isHesitation(parts[i].text, language, gapAfter(parts, i)) {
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

func gapAfter(parts []part, i int) string {
	if i+1 < len(parts) && !parts[i+1].word {
		return parts[i+1].text
	}
	return ""
}

// isHesitation says whether word is a pause sound in a dictation in language. "um" is also a word: German "at" (Um
// drei Uhr) and Portuguese "one" (Só mais um). It is a hesitation in English, never in another chosen language, and
// with the language detected only where English writes the pause, before a comma or an ellipsis ("Um, so").
func isHesitation(word, language, gap string) bool {
	lower := strings.ToLower(word)
	if !hesitation.MatchString(lower) {
		return false
	}
	if lower != "um" {
		return true
	}
	language = strings.ToLower(language)
	switch {
	case strings.HasPrefix(language, "en"):
		return true
	case language == "" || language == "auto":
		return strings.HasPrefix(gap, ",") || strings.HasPrefix(gap, "…") || strings.HasPrefix(gap, "...")
	}
	return false
}

// closeGap joins the gaps on both sides of a removed filler into one: the punctuation that ends a sentence and the
// longest run of line breaks survive, the filler's own commas and spaces do not. capitalize says whether the next word
// now starts a sentence.
func closeGap(before, after string, wordBefore, wordAfter bool) (gap string, capitalize bool) {
	if !wordBefore {
		return "", wordAfter
	}
	punctuation := strings.TrimRight(before, gapEdge+"\n")
	if punctuation == "" {
		rest := strings.TrimLeft(strings.TrimPrefix(strings.TrimLeft(after, gapEdge+"\n"), "..."), gapEdge+"\n")
		punctuation = strings.TrimSpace(rest)
	}
	if !wordAfter {
		return punctuation, false
	}
	breaks := strings.Repeat("\n", max(strings.Count(before, "\n"), strings.Count(after, "\n")))
	ends := strings.HasSuffix(punctuation, ".") || strings.HasSuffix(punctuation, "?") || strings.HasSuffix(punctuation, "!")
	if breaks != "" {
		return punctuation + breaks, true
	}
	return punctuation + " ", ends
}

func capitalized(word string) string {
	first, size := utf8.DecodeRuneInString(word)
	return string(unicode.ToUpper(first)) + word[size:]
}
