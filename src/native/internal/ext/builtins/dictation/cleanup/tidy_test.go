package cleanup

import "testing"

func TestTidyRemovesHesitationsAndClosesUpAroundThem(t *testing.T) {
	cases := map[string]string{
		"Um, so I think we should, uh, ship it.": "So I think we should ship it.",
		"the cache is, um, stale.":               "the cache is stale.",
		"It is stale, um.":                       "It is stale.",
		"That's right. Uh, let me check.":        "That's right. Let me check.",
		"can you uhh send me the link":           "can you send me the link",
		"Uh, yes.":                               "Yes.",
		"um uh so we go":                         "So we go",
		"Hmm... I'm not sure.":                   "I'm not sure.",
		"First line.\nUm, second line.":          "First line.\nSecond line.",
		"Erm, ehm, ok":                           "Ok",
		"um":                                     "",
		"nothing to remove here":                 "nothing to remove here",
		"an umbrella, an uh-huh and Uhura stay":  "an umbrella, an uh-huh and Uhura stay",
		"a 5 mm screw":                           "a 5 mm screw",
		"mmm, I like that":                       "I like that",
		"Eh, bueno, creo que sí.":                "Eh, bueno, creo que sí.",
	}
	for transcript, want := range cases {
		if got := Tidy(transcript, "auto"); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", transcript, got, want)
		}
	}
}

func TestTidyKeepsThePortugueseWordUm(t *testing.T) {
	if got := Tidy("Comprei um carro, uh, ontem.", "pt"); got != "Comprei um carro ontem." {
		t.Fatalf("Tidy = %q, want the article kept and the hesitation gone", got)
	}
}
