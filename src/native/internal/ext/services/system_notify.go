package services

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Limits on one notification: the title is short, the body a sentence or two.
const (
	maxNotificationTitle = 120
	maxNotificationBody  = 500
)

// notify shows one notification. It needs the notify declaration and the host's notifications capability, and it
// shares a rate limit so an extension cannot flood the user.
func (h *Handler) notify(ctx context.Context, raw json.RawMessage) error {
	if err := h.require(api.CapabilityNotify); err != nil {
		return err
	}
	var args protocol.NotifyArgs
	if err := decodeArgs(raw, &args); err != nil {
		return err
	}
	if err := checkNotification(args); err != nil {
		return err
	}
	if h.deps.Notifier == nil || !h.deps.Capabilities.Supported(platform.CapabilityNotifications) {
		return unavailable("notifications are not available on this system")
	}
	if !h.notifications.allow() {
		return rateExceeded("notifications")
	}
	if err := h.admitDesktopEffect(ctx); err != nil {
		return err
	}
	if args.Action == nil {
		return notificationFailure(h.deps.Notifier.Show(args.Title, args.Body))
	}
	return h.postWithAction(args)
}

// postWithAction shows a notification whose click runs a command of this extension. The host keeps the action and the
// notification carries only the identifier it was kept under.
func (h *Handler) postWithAction(args protocol.NotifyArgs) error {
	if h.deps.NoticeActions == nil {
		return unavailable("notification actions are not available on this system")
	}
	if err := args.Action.Validate(); err != nil {
		return invalid("%s", err)
	}
	if h.deps.CommandDeclared != nil {
		if declared, known := h.deps.CommandDeclared(h.manifest.ID, args.Action.Command); known && !declared {
			return invalid("a notification action runs a command the extension declares; %q is not one", args.Action.Command)
		}
	}
	id, err := h.deps.NoticeActions.Remember(h.manifest.ID, *args.Action)
	if err != nil {
		return invalid("%s", err)
	}
	return notificationFailure(h.deps.Notifier.Post(platform.Notice{ID: id, Title: args.Title, Body: args.Body}))
}

// NoticeActions keeps what a click on a notification does. See package noticeactions.
type NoticeActions interface {
	Remember(extensionID string, action api.NotificationAction) (id string, err error)
}

// checkNotification refuses an empty title and text longer than the limits.
func checkNotification(args protocol.NotifyArgs) error {
	switch {
	case args.Title == "":
		return invalid("a notification needs a title")
	case len(args.Title) > maxNotificationTitle:
		return invalid("a notification title is at most %d characters", maxNotificationTitle)
	case len(args.Body) > maxNotificationBody:
		return invalid("a notification body is at most %d characters", maxNotificationBody)
	}
	return nil
}

// notificationFailure maps the notifier's refusal to the permission error the extension can show.
func notificationFailure(err error) error {
	if errors.Is(err, platform.ErrDenied) {
		return serviceError{failure: api.Failure{Code: api.CodePermission, Message: "notifications are turned off for Nevermind"}, cause: api.ErrPermission}
	}
	return err
}
