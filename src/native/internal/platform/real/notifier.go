package real

import (
	"errors"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// notifier shows desktop notifications through MyGo.
type notifier struct{}

// Post displays a notification that reports its click through OnClick.
func (notifier) Post(notice platform.Notice) error {
	err := mygo.NewNotification(mygo.NotificationOptions{ID: notice.ID, Title: notice.Title, Body: notice.Body}).Show()
	if errors.Is(err, mygo.ErrNotificationsDenied) {
		return platform.ErrDenied
	}
	return err
}

// OnClick reports the clicks of every notification of the app, including those of an earlier run.
func (notifier) OnClick(fn func(id string)) (off func()) {
	return mygo.App.OnNotificationClick(fn)
}

// Show displays a notification. A refusal by the user or the OS returns platform.ErrDenied.
func (notifier) Show(title, body string) error {
	err := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show()
	if errors.Is(err, mygo.ErrNotificationsDenied) {
		return platform.ErrDenied
	}
	return err
}
