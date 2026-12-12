package app

import (
	"context"
	"time"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/ext/noticeactions"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

// noticeActionBook is the book of what a click on an extension's notification runs. It lives in the user store, so a
// click after a restart still finds its action. It is nil when this instance has no writable store; a notification
// with an action is then refused, as the extension is told.
func (p *App) noticeActionBook() *noticeactions.Book {
	if p.noticeActions != nil || p.userStore == nil || p.userReadOnly {
		return p.noticeActions
	}
	p.noticeActions = noticeactions.New(noticeactions.DocumentIn(p.userStore), time.Now)
	if p.ports.Notifier != nil {
		off := p.ports.Notifier.OnClick(p.runNoticeAction)
		mygo.App.OnQuit(off)
	}
	return p.noticeActions
}

// runNoticeAction answers a click on a notification: the command its extension asked for runs as `nvm run` runs it,
// which opens the palette on its view. A notification the book does not know, such as one of the app's own, is ignored.
func (p *App) runNoticeAction(id string) {
	book := p.noticeActions
	if book == nil {
		return
	}
	entry, ok := book.Resolve(id)
	if !ok {
		return
	}
	safego.Go("notice.action", func(ctx context.Context) {
		response := p.dispatchActionCommand(ctx, extensionShortcutPrefix+entry.ExtensionID+":"+entry.Command, actioncli.Arguments(entry.Arguments))
		if response.Outcome == actioncli.Rejected || response.Outcome == actioncli.Failed {
			logx.Default().Warn("notification.action.refused", logx.F{"extension": entry.ExtensionID, "command": entry.Command, "message": response.Message})
		}
	})
}

// noticeActionBookPort is the book as the extension services take it: a nil book stays a nil port, so a notification
// with an action answers unavailable instead of failing on a typed nil.
func (p *App) noticeActionBookPort() services.NoticeActions {
	if book := p.noticeActionBook(); book != nil {
		return book
	}
	return nil
}
