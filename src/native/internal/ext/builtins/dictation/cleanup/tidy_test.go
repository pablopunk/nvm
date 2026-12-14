package cleanup

import "testing"

func TestTidyRemovesHesitationsAndClosesUpAroundThem(t *testing.T) {
	cases := map[string]string{
		"Uh, so I think we should, uh, ship it.": "So I think we should ship it.",
		"the cache is, uhm, stale.":              "the cache is stale.",
		"It is stale, uh.":                       "It is stale.",
		"That's right. Uh, let me check.":        "That's right. Let me check.",
		"can you uhh send me the link":           "can you send me the link",
		"Uh, yes.":                               "Yes.",
		"uh uhm so we go":                        "So we go",
		"Hmm... I'm not sure.":                   "I'm not sure.",
		"First line.\nUh, second line.":          "First line.\nSecond line.",
		"Erm, ehm, ok":                           "Ok",
		"uh":                                     "",
		"nothing to remove here":                 "nothing to remove here",
		"an umbrella, an uh-huh and Uhura stay":  "an umbrella, an uh-huh and Uhura stay",
		"a 5 mm screw":                           "a 5 mm screw",
		"mmm, I like that":                       "I like that",
		"Eh, bueno, creo que sí.":                "Eh, bueno, creo que sí.",
	}
	for transcript, want := range cases {
		if got := Tidy(transcript); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", transcript, got, want)
		}
	}
}

func TestTidyLeavesTheWordUmToTheModel(t *testing.T) {
	for _, transcript := range []string{"Um drei Uhr treffen wir uns.", "Só mais um, por favor.", "Comprei um carro."} {
		if got := Tidy(transcript); got != transcript {
			t.Errorf("Tidy(%q) = %q, want it unchanged", transcript, got)
		}
	}
	if got := Tidy("Umm, so we ship."); got != "So we ship." {
		t.Errorf("Tidy = %q, want the stretched hesitation gone", got)
	}
}

func TestTidyKeepsParagraphBreaksAroundAHesitation(t *testing.T) {
	if got := Tidy("Done. Uh,\n\nNext step"); got != "Done.\n\nNext step" {
		t.Fatalf("Tidy = %q, want the paragraph break kept", got)
	}
}
