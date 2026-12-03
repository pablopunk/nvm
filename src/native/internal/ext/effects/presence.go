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
	// PresenceBackground is a run nobody started by hand, such as a job, a trigger or a scheduled run, and every
	// request that is not a run, such as a search or a menu bar render. It is the presence of a request that has none.
	PresenceBackground Presence = iota
	// PresenceUser is a run the user started: a palette action, a shortcut, a menu bar click, or a chat turn.
	PresenceUser
)

type presenceKey struct{}

// WithPresence records on ctx whether the user is present. A background mark is never lifted by a nested call, such
// as a job's call of another extension's AI tool.
func WithPresence(ctx context.Context, presence Presence) context.Context {
	if recorded, ok := ctx.Value(presenceKey{}).(Presence); ok && recorded == PresenceBackground {
		return ctx
	}
	return context.WithValue(ctx, presenceKey{}, presence)
}

// PresenceOf says whether the user is present for a service call. A recorded presence holds for runs. An AI tool call
// or a program without one runs in a chat turn, where the user is. Anything else is background.
func PresenceOf(ctx context.Context) Presence {
	method := protocol.RequestMethodOf(ctx)
	recorded, ok := ctx.Value(presenceKey{}).(Presence)
	switch {
	case ok && recorded == PresenceBackground:
		return PresenceBackground
	case method == protocol.MethodRun && ok:
		return recorded
	case method == protocol.MethodAITool || method == protocol.MethodProgram:
		return PresenceUser
	default:
		return PresenceBackground
	}
}

// backgroundReasons are the launch reasons of runs nobody started by hand.
var backgroundReasons = map[string]bool{"startup": true, "interval": true, "once": true}

// PresenceOfLaunch says whether the user started a run, from the launch context the host built for it.
func PresenceOfLaunch(launch api.LaunchContext) Presence {
	if backgroundReasons[launch.Reason] || strings.HasPrefix(launch.Reason, "event:") {
		return PresenceBackground
	}
	if launch.Trigger != nil && launch.Reason != "manual" {
		return PresenceBackground
	}
	return PresenceUser
}
