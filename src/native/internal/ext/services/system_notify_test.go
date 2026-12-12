package services

import (
	"context"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func notifyCall(t *testing.T, h *Handler, title, body string) protocol.ServiceReply {
	t.Helper()
	return serve(t, h, protocol.ServiceSystem, protocol.OpNotify, protocol.NotifyArgs{Title: title, Body: body})
}

func notifyHost(t *testing.T) (*fake.Notifier, *Handler, Deps) {
	t.Helper()
	_, deps := newDesktopHost(t, platform.CapabilityNotifications)
	notifier := fake.NewNotifier()
	deps.Notifier = notifier
	return notifier, desktopHandler(t, deps, api.CapabilitySystem), deps
}

func TestNotifyShowsTheTitleAndBodyWhenDeclared(t *testing.T) {
	notifier, h, _ := notifyHost(t)
	mustOK(t, notifyCall(t, h, "Timer", "Tea is ready"))
	shown := notifier.Shown()
	if len(shown) != 1 || shown[0].Title != "Timer" || shown[0].Body != "Tea is ready" {
		t.Fatalf("shown = %+v, want one notification with the title and body", shown)
	}
}

func TestNotifyNeedsTheNotifyDeclaration(t *testing.T) {
	notifier, _, deps := notifyHost(t)
	undeclared := desktopHandler(t, deps)
	requireCode(t, notifyCall(t, undeclared, "Timer", "Done"), api.CodePermission, "notify")
	if len(notifier.Shown()) != 0 {
		t.Fatal("an undeclared notification reached the notifier")
	}
}

func TestNotifyIsUnavailableWithoutTheCapability(t *testing.T) {
	_, deps := newDesktopHost(t)
	deps.Notifier = fake.NewNotifier()
	h := desktopHandler(t, deps, api.CapabilitySystem)
	requireCode(t, notifyCall(t, h, "Timer", "Done"), api.CodeUnavailable, "not available")
}

func TestNotifyReportsARefusalAsPermission(t *testing.T) {
	notifier, h, _ := notifyHost(t)
	notifier.FailNext(fake.OpNotifierShow, platform.ErrDenied)
	requireCode(t, notifyCall(t, h, "Timer", "Done"), api.CodePermission, "turned off")
}

func TestNotifyRejectsAnEmptyTitleAndOversizedText(t *testing.T) {
	_, h, _ := notifyHost(t)
	requireCode(t, notifyCall(t, h, "", "Done"), api.CodeInvalid, "title")
	requireCode(t, notifyCall(t, h, strings.Repeat("t", maxNotificationTitle+1), "Done"), api.CodeInvalid, "title")
	requireCode(t, notifyCall(t, h, "Timer", strings.Repeat("b", maxNotificationBody+1)), api.CodeInvalid, "body")
}

func TestNotifyIsRateLimited(t *testing.T) {
	_, h, _ := notifyHost(t)
	for range notificationsPerMinute {
		mustOK(t, notifyCall(t, h, "Timer", "Done"))
	}
	requireCode(t, notifyCall(t, h, "Timer", "Done"), api.CodeQuota, "rate limited")
}

type countingNotifier struct {
	calls int
	err   error
}

func (n *countingNotifier) Show(_, _ string) error {
	n.calls++
	return n.err
}

func (n *countingNotifier) Post(platform.Notice) error {
	n.calls++
	return n.err
}

func (n *countingNotifier) OnClick(func(string)) func() { return func() {} }

// fakeActions is the host's book of notification actions.
type fakeActions struct {
	kept map[string]api.NotificationAction
	by   map[string]string
}

func (a *fakeActions) Remember(extensionID string, action api.NotificationAction) (string, error) {
	if err := action.Validate(); err != nil {
		return "", err
	}
	id := "nvm-" + extensionID
	if a.kept == nil {
		a.kept, a.by = map[string]api.NotificationAction{}, map[string]string{}
	}
	a.kept[id], a.by[id] = action, extensionID
	return id, nil
}

func TestNotifyWithAnActionPostsOnlyAnOpaqueIdentifierAndKeepsTheAction(t *testing.T) {
	notifier, _, deps := notifyHost(t)
	actions := &fakeActions{}
	deps.NoticeActions = actions
	h := desktopHandler(t, deps, api.CapabilitySystem)
	action := &api.NotificationAction{Command: "open-result", Arguments: map[string]string{"id": "p1"}}
	mustOK(t, serve(t, h, protocol.ServiceSystem, protocol.OpNotify, protocol.NotifyArgs{Title: "Prompt", Body: "Ready", Action: action}))

	shown := notifier.Shown()
	if len(shown) != 1 || shown[0].ID == "" || shown[0].Title != "Prompt" {
		t.Fatalf("shown = %+v, want one notification with an identifier", shown)
	}
	if strings.Contains(shown[0].Body+shown[0].Title+shown[0].ID, "open-result") {
		t.Fatalf("the action leaked into what the system shows: %+v", shown[0])
	}
	if got := actions.kept[shown[0].ID]; got.Command != "open-result" || got.Arguments["id"] != "p1" {
		t.Fatalf("kept = %+v", actions.kept)
	}
	if actions.by[shown[0].ID] != h.manifest.ID {
		t.Fatalf("the action must belong to the posting extension, got %q", actions.by[shown[0].ID])
	}
}

func TestNotifyWithAnInvalidOrUnsupportedActionIsRefusedBeforeAnythingShows(t *testing.T) {
	notifier, _, deps := notifyHost(t)
	deps.NoticeActions = &fakeActions{}
	h := desktopHandler(t, deps, api.CapabilitySystem)
	requireCode(t, serve(t, h, protocol.ServiceSystem, protocol.OpNotify, protocol.NotifyArgs{Title: "T", Action: &api.NotificationAction{}}), api.CodeInvalid, "command")
	deps.NoticeActions = nil
	h = desktopHandler(t, deps, api.CapabilitySystem)
	requireCode(t, serve(t, h, protocol.ServiceSystem, protocol.OpNotify, protocol.NotifyArgs{Title: "T", Action: &api.NotificationAction{Command: "c"}}), api.CodeUnavailable, "action")
	if len(notifier.Shown()) != 0 {
		t.Fatalf("shown = %+v", notifier.Shown())
	}
}

func TestNotifyAdmissionThroughServe(t *testing.T) {
	for _, state := range []string{"cancelled", "stopped", "closed", "normal", "denied", "missing"} {
		t.Run(state, func(t *testing.T) {
			_, deps := newDesktopHost(t, platform.CapabilityNotifications)
			notifier := &countingNotifier{}
			deps.Notifier = notifier
			if state == "missing" {
				deps.Notifier = nil
			}
			if state == "denied" {
				notifier.err = platform.ErrDenied
			}
			h := desktopHandler(t, deps, api.CapabilitySystem)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch state {
			case "cancelled":
				cancel()
			case "stopped":
				lifetime, stop := context.WithCancel(context.Background())
				stop()
				ctx = protocol.WithLifetime(ctx, lifetime)
			case "closed":
				_ = h.Close()
			}
			reply := h.Serve(ctx, protocol.ServiceCall{Service: protocol.ServiceSystem, Op: protocol.OpNotify, Args: mustRaw(t, protocol.NotifyArgs{Title: "Timer", Body: "Done"})})
			switch state {
			case "normal":
				mustOK(t, reply)
			case "denied":
				requireCode(t, reply, api.CodePermission, "turned off")
			case "missing", "closed":
				requireCode(t, reply, api.CodeUnavailable, "")
			default:
				requireCode(t, reply, api.CodeCancelled, "")
			}
			want := 0
			if state == "normal" || state == "denied" {
				want = 1
			}
			if notifier.calls != want {
				t.Fatalf("Show calls = %d, want %d", notifier.calls, want)
			}
		})
	}
}

func TestNotifyRefusesAnActionThatNamesAnotherExtensionsOrAnUndeclaredCommand(t *testing.T) {
	notifier, _, deps := notifyHost(t)
	deps.NoticeActions = &fakeActions{}
	deps.CommandDeclared = func(_, command string) (bool, bool) { return command == "open-result", true }
	h := desktopHandler(t, deps, api.CapabilitySystem)
	post := func(command string) protocol.ServiceReply {
		return serve(t, h, protocol.ServiceSystem, protocol.OpNotify, protocol.NotifyArgs{Title: "T", Action: &api.NotificationAction{Command: command}})
	}
	requireCode(t, post("other.extension:open-result"), api.CodeInvalid, ":")
	requireCode(t, post("delete-everything"), api.CodeInvalid, "declares")
	if len(notifier.Shown()) != 0 {
		t.Fatalf("shown = %+v", notifier.Shown())
	}
	mustOK(t, post("open-result"))
}
