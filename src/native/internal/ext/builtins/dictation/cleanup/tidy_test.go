package cleanup

import "testing"

func TestTidyRemovesHesitationsAndClosesUpAroundThem(t *testing.T) {
	cases := map[string]string{
		"Um, so I think we should, uh, ship it.": "So I think we should ship it.",
		"the cache is, um, stale.":               "the cache is stale.",
		"It is stale, uh.":                       "It is stale.",
		"That's right. Uh, let me check.":        "That's right. Let me check.",
		"can you uhh send me the link":           "can you send me the link",
		"Uh, yes.":                               "Yes.",
		"uh uhm so we go":                        "So we go",
		"Hmm... I'm not sure.":                   "I'm not sure.",
		"First line.\nUm, second line.":          "First line.\nSecond line.",
		"Erm, ehm, ok":                           "Ok",
		"uh":                                     "",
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

func TestTidyKeepsTheWordUmOutsideEnglish(t *testing.T) {
	cases := []struct{ transcript, language, want string }{
		{"Comprei um carro, uh, ontem.", "pt", "Comprei um carro ontem."},
		{"Um drei Uhr, uh, treffen wir uns.", "de", "Um drei Uhr treffen wir uns."},
		{"Só mais um.", "auto", "Só mais um."},
		{"Um drei Uhr.", "auto", "Um drei Uhr."},
		{"Um, so we ship.", "auto", "So we ship."},
		{"um we ship", "en", "We ship"},
	}
	for _, c := range cases {
		if got := Tidy(c.transcript, c.language); got != c.want {
			t.Errorf("Tidy(%q, %q) = %q, want %q", c.transcript, c.language, got, c.want)
		}
	}
}

func TestTidyKeepsParagraphBreaksAroundAHesitation(t *testing.T) {
	if got := Tidy("Done. Um,\n\nNext step", "auto"); got != "Done.\n\nNext step" {
		t.Fatalf("Tidy = %q, want the paragraph break kept", got)
	}
}
