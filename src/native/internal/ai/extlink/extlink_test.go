package extlink

import "testing"

func TestMarkdownLinksToTheExtensionAndReadsBack(t *testing.T) {
	got := Markdown("user.weather-menubar", "Weather [beta]")
	if want := `[Weather \[beta\]](nvm://extension/user.weather-menubar)`; got != want {
		t.Fatalf("Markdown = %q, want %q", got, want)
	}
	if id, ok := ID(Destination("user.weather-menubar")); !ok || id != "user.weather-menubar" {
		t.Fatalf("ID = %q, %v", id, ok)
	}
}

func TestMarkdownFallsBackToTheIDForAnEmptyTitle(t *testing.T) {
	if got := Markdown("user.a", ""); got != "[user.a](nvm://extension/user.a)" {
		t.Fatalf("Markdown = %q", got)
	}
}

func TestIDRefusesOtherAddresses(t *testing.T) {
	for _, dest := range []string{"https://example.com", "nvm://extension/", "nvm://auth/callback", "nvm://extension/a/b", "nvm://extension/a?x=1"} {
		if id, ok := ID(dest); ok {
			t.Fatalf("ID(%q) = %q, want none", dest, id)
		}
	}
}
