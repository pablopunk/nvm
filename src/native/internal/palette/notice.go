package palette

import (
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// Notice is a banner between the search field and the results: what is wrong and the one action that fixes
// it. The host sets it while the problem lasts and clears it when the problem is gone. Action runs when the
// button is pressed.
type Notice struct {
	Icon        string
	Title       string
	Detail      string
	ActionLabel string
	Alert       bool
	Action      func()
}

// SetNotice shows n above the results, or clears the banner when n is nil.
func (p *Palette) SetNotice(n *Notice) {
	p.notice = n
	p.touch()
}

// noticeRow draws the banner, when there is one, and runs its action when the button is pressed. It is made again
// when another notice is set.
func (p *Palette) noticeRow() {
	ui.DynamicOn(func() *Notice { p.revision(); return p.notice }, func(n *Notice) {
		if n == nil {
			return
		}
		design.Notice(design.NoticeData{Icon: n.Icon, Title: n.Title, Detail: n.Detail, ActionLabel: n.ActionLabel, Alert: n.Alert, OnAction: p.noticeAction(n)})
	})
}

// noticeAction is the press of a notice's button: its Action, after which the palette follows what it changed.
func (p *Palette) noticeAction(n *Notice) func() {
	if n.Action == nil {
		return nil
	}
	return func() {
		n.Action()
		p.touch()
	}
}

// announceNotice tells assistive technology about an alert once, when it appears, so a screen reader user hears the
// problem without the banner repeating it.
func (p *Palette) announceNotice() {
	n := p.notice
	if n == nil || !n.Alert || p.announcedNotice == n {
		return
	}
	p.announcedNotice = n
	ui.Current().Announce(n.Title + ". " + n.Detail)
}
