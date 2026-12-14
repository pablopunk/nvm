package cleanup

import (
	"strings"
	"testing"
)

func TestPromptWithoutTermsIsTheTranscriptInItsTag(t *testing.T) {
	if got := Prompt("hi there", Terms{}); got != "<transcript>\nhi there\n</transcript>" {
		t.Fatalf("Prompt = %q, want only the tagged transcript", got)
	}
}

func TestPromptNamesDictionaryBeforeScreenTerms(t *testing.T) {
	got := Prompt("x", Terms{Dictionary: []string{"Nevermind"}, Screen: []string{"Figma"}})
	dictionary := strings.Index(got, "<dictionary>")
	screen := strings.Index(got, "<screen>")
	transcript := strings.Index(got, "<transcript>")
	if dictionary < 0 || screen < dictionary || transcript < screen {
		t.Fatalf("Prompt = %q, want the dictionary, then the screen terms, then the transcript", got)
	}
}

func TestPromptBudgetsTheDictionaryAndTheScreen(t *testing.T) {
	long := strings.Repeat("Z", 5000)
	got := Prompt("x", Terms{Dictionary: []string{long}, Screen: []string{long}})
	if want := dictionaryPromptChars + screenPromptChars; strings.Count(got, "Z") != want {
		t.Fatalf("prompt keeps %d terms characters, want %d", strings.Count(got, "Z"), want)
	}
}

func TestPromptKeepsTheScreenNamesAheadOfItsPlainWords(t *testing.T) {
	plain := make([]string, 0, 400)
	for range 400 {
		plain = append(plain, "ordinary")
	}
	got := Prompt("x", Terms{Screen: append(plain, "cleanTranscript", "Grafana", "v2.0")})
	for _, name := range []string{"cleanTranscript", "Grafana", "v2.0"} {
		if !strings.Contains(got, name) {
			t.Fatalf("Prompt = %q, want the screen name %q kept within the budget", got, name)
		}
	}
}
