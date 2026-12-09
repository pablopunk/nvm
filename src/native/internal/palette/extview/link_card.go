package extview

import (
	"net/url"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// Link card statuses. The host sets them; off means the user turned link previews off, and the card is not drawn.
const (
	linkLoading     = "loading"
	linkReady       = "ready"
	linkUnavailable = "unavailable"
	linkOff         = "off"
)

// Geometry and type sizes of the link card.
const (
	linkCardRadius   = 12
	linkCardPadding  = 10
	linkCardInfoPt   = 11
	linkCardTitlePt  = 13
	linkCardTextPt   = 12
	linkCardImageFit = ui.Contain
)

// Words the card shows while the preview is not there yet, or will not come.
const (
	linkTitleLoading     = "Loading preview…"
	linkTitleFailed      = "Preview unavailable"
	linkTitleNone        = "No title on this page"
	linkDescriptionFails = "This page could not be previewed."
)

// drawLinkCard draws the preview of a web address: its picture, site and title, and a description. It shows the
// address's host at once and fills in as the host reads the page.
func (s *Session) drawLinkCard(link api.LinkCard) {
	card := s.linkStatus(link)
	if card.Status == linkOff {
		return
	}
	t := design.Tokens()
	picture := s.bitmap(&api.Image{Src: card.Image})
	// TODO(mygo 1.0): .Background(t.Raised) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(t.EdgeSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Padding(linkCardPadding), style.Radius(linkCardRadius), style.Background(t.Raised), style.BorderWidth(1), style.BorderColor(t.EdgeSubtle)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if picture != nil {
			ui.Image(picture).Fit(linkCardImageFit).Style(style.Width(style.Fill), style.Height(style.Fill))
		}
		// TODO(mygo 1.0): .TextColor(t.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(linkSite(card)).Style(style.FontSize(linkCardInfoPt), style.TextColor(t.Tertiary))
		// TODO(mygo 1.0): .TextColor(t.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(linkTitle(card)).Style(style.FontSize(linkCardTitlePt), style.TextColor(t.Strong))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if description := linkDescription(card); description != "" {
			// TODO(mygo 1.0): .TextColor(t.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(description).Style(style.FontSize(linkCardTextPt), style.TextColor(t.Secondary))
		}
	})
}

// linkStatus asks the host for the current state of a card's address. Without a host reader the card is off.
func (s *Session) linkStatus(link api.LinkCard) api.LinkCard {
	if s.deps.LinkCard == nil {
		return api.LinkCard{URL: link.URL, Status: linkOff}
	}
	return s.deps.LinkCard(link.URL)
}

// linkSite names the site of a card: the site name the page gave, or the host of the address without "www.".
func linkSite(card api.LinkCard) string {
	if card.SiteName != "" {
		return card.SiteName
	}
	parsed, err := url.Parse(card.URL)
	if err != nil {
		return card.URL
	}
	return trimWWW(parsed.Hostname())
}

// trimWWW drops a leading "www." from a host name.
func trimWWW(host string) string {
	const prefix = "www."
	if len(host) > len(prefix) && host[:len(prefix)] == prefix {
		return host[len(prefix):]
	}
	return host
}

// linkTitle is the headline of a card in each state.
func linkTitle(card api.LinkCard) string {
	switch card.Status {
	case linkReady:
		if card.Title != "" {
			return card.Title
		}
		return linkTitleNone
	case linkUnavailable:
		return linkTitleFailed
	}
	return linkTitleLoading
}

// linkDescription is the second line of a card, when it has one.
func linkDescription(card api.LinkCard) string {
	switch card.Status {
	case linkReady:
		return card.Description
	case linkUnavailable:
		return linkDescriptionFails
	}
	return ""
}
