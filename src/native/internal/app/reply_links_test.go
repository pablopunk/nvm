package app

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/extlink"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
)

// replyLinksFixture is the palette with the good fixture extension installed and the reply links attached.
func replyLinksFixture(t *testing.T) *App {
	t.Helper()
	p := goldenPalette(t)
	m := newFixtureManager(t, "acme.good")
	waitForState(t, m, "acme.good", supervisor.StateRunning)
	p.exts.mgr.Store(m)
	p.attachReplyLinks()
	return p
}

// TestAReplyLinkToAnExtensionOpensItInTheExtensionsList: a click on the link a reply names an extension with opens the
// Extensions list with that extension's row chosen.
func TestAReplyLinkToAnExtensionOpensItInTheExtensionsList(t *testing.T) {
	p := replyLinksFixture(t)
	p.md.OnLink(extlink.Destination("acme.good"))
	if got := p.Top().Title; got != extensionsViewTitle {
		t.Fatalf("top view = %q, want the Extensions list", got)
	}
	if rows := p.Results(); p.Chosen() >= len(rows) || rows[p.Chosen()].ID != "acme.good" {
		t.Fatalf("chosen row %d of %d; want acme.good's", p.Chosen(), len(rows))
	}
	if _, colored := p.md.LinkColor(extlink.Destination("acme.good")); colored {
		t.Fatal("a link to an installed extension is colored as plain text")
	}
	if p.md.Preview(extlink.Destination("acme.good")) == nil {
		t.Fatal("a link to an installed extension has no preview")
	}
}

// TestAReplyLinkToAnUnknownExtensionReadsAsText: a link to an extension that is not installed, as one the model made
// up, opens nothing and is colored as the reply's text.
func TestAReplyLinkToAnUnknownExtensionReadsAsText(t *testing.T) {
	p := replyLinksFixture(t)
	before := p.Top()
	p.md.OnLink(extlink.Destination("user.made-up"))
	p.md.OnLink("javascript:alert(1)")
	if p.Top() != before {
		t.Fatalf("an unknown link opened %q", p.Top().Title)
	}
	if _, colored := p.md.LinkColor(extlink.Destination("user.made-up")); !colored {
		t.Fatal("a link to an extension that is not installed looks like a link")
	}
	if _, colored := p.md.LinkColor("https://example.com"); colored {
		t.Fatal("a web link lost the link color")
	}
	if p.md.Preview("https://example.com") != nil {
		t.Fatal("a web link lost the default tip")
	}
}
