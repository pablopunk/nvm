package effects

import (
	"context"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// Presence says whether the user is there to answer a question about an effect.
type Presence int

const (
	// PresenceBackground is every request that a trusted entry point did not mark as the user's: jobs, triggers,
	// scheduled runs, view refreshes, follow-up actions, searches, loads and menu bar renders.
	PresenceBackground Presence = iota
	// PresenceUser is a request the user started by hand: a palette command or action they chose, a form they
	// submitted, a shortcut they pressed, a menu bar item they clicked, or a chat turn they sent.
	PresenceUser
)

type presenceKey struct{}

// WithUserPresence marks ctx as a request the user started by hand. Only the host's entry points for a user's own
// action call it. A request already marked background stays background.
func WithUserPresence(ctx context.Context) context.Context {
	if recorded, ok := ctx.Value(presenceKey{}).(Presence); ok && recorded == PresenceBackground {
		return ctx
	}
	return context.WithValue(ctx, presenceKey{}, PresenceUser)
}

// WithBackground marks ctx as background for good: no later mark, such as a nested call's, makes it the user's.
func WithBackground(ctx context.Context) context.Context {
	return context.WithValue(ctx, presenceKey{}, PresenceBackground)
}

// userMethods are the request methods that can run a user's own action. A search, a load or a render never does,
// whatever its context says.
var userMethods = map[string]bool{protocol.MethodRun: true, protocol.MethodAITool: true, protocol.MethodProgram: true}

// PresenceOf says whether the user is present for a service call: only when an entry point marked the request as the
// user's and the request runs an action. Anything else is background.
func PresenceOf(ctx context.Context) Presence {
	recorded, ok := ctx.Value(presenceKey{}).(Presence)
	if ok && recorded == PresenceUser && userMethods[protocol.RequestMethodOf(ctx)] {
		return PresenceUser
	}
	return PresenceBackground
}

// backgroundReasons are the launch reasons of runs nobody started by hand.
var backgroundReasons = map[string]bool{"startup": true, "interval": true, "schedule": true, "once": true, "refresh": true}

// LaunchIsBackground reports whether the launch context the host built says nobody started the run by hand, whatever
// the caller marked. A job's run is background even when the user asked for it with Run now.
func LaunchIsBackground(launch api.LaunchContext) bool {
	return backgroundReasons[launch.Reason] || strings.HasPrefix(launch.Reason, "event:") || launch.Trigger != nil ||
		launch.Refresh || len(launch.AppEvents) > 0
}

// MarkedAsUsers reports whether a trusted entry point marked ctx as a request the user started by hand, whatever the
// request then runs. A chat turn's own tools read it: the turn is the user's only when they typed it.
func MarkedAsUsers(ctx context.Context) bool {
	recorded, ok := ctx.Value(presenceKey{}).(Presence)
	return ok && recorded == PresenceUser
}
