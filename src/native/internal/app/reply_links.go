package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/pablopunk/nvm/native/internal/ai/extlink"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
)

// attachReplyLinks makes the links in chat replies the app's: a link to an installed extension opens it in the
// Extensions list, one to an extension that is not installed reads as plain text, and a web link opens in the browser.
func (p *App) attachReplyLinks() {
	p.md.OnLink = p.followReplyLink
	p.md.LinkColor = p.replyLinkColor
	p.md.Preview = p.replyLinkPreview
}

// followReplyLink does what a click on a reply's link to dest does.
func (p *App) followReplyLink(dest string) {
	if id, ok := extlink.ID(dest); ok {
		if _, installed := p.installedExtension(id); installed {
			p.Push(p.extensionsViewSelecting(id))
		}
		return
	}
	if ui.SafeToOpen(dest) {
		_ = mygo.Shell.OpenExternal(dest)
	}
}

// replyLinkColor colors a link to an extension that is not installed as the reply's text, so a name the model made up
// never looks like a link that works.
func (p *App) replyLinkColor(dest string) (markdown.Color, bool) {
	id, ok := extlink.ID(dest)
	if !ok {
		return markdown.Color{}, false
	}
	if _, installed := p.installedExtension(id); installed {
		return markdown.Color{}, false
	}
	return design.Tokens().Primary, true
}

// replyLinkPreview is the tip of a link to an extension: its title and state, or that it is not installed.
func (p *App) replyLinkPreview(dest string) func(tip ui.Element) {
	id, ok := extlink.ID(dest)
	if !ok {
		return nil
	}
	listing, installed := p.installedExtension(id)
	return func(tip ui.Element) {
		k := design.Tokens()
		tip.Style(s.Gap(2), s.Padding(4, 8), s.Radius(design.InnerRadius), s.Background(k.Surface))
		if !installed {
			ui.Text("Not installed").Style(s.FontSize(12), s.TextColor(k.Muted))
			return
		}
		ui.Text(extensionTitle(listing)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(k.Strong))
		ui.Text(extensionStateLabel(listing)).Style(s.FontSize(11), s.TextColor(k.Muted))
	}
}

// installedExtension is the listing of extension id, or false when it is not installed or extensions are still loading.
func (p *App) installedExtension(id string) (manager.Listing, bool) {
	ctl := p.currentExtensionController()
	if ctl == nil {
		return manager.Listing{}, false
	}
	for _, listing := range ctl.List() {
		if listing.ID == id {
			return listing, true
		}
	}
	return manager.Listing{}, false
}
