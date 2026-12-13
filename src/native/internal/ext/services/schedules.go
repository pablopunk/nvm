package services

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// SchedulesSurface is the host's side of the recurring runs an extension registers: it keeps them across restarts and
// runs them as background jobs. The surface acts for the extension it is called with and never for another.
type SchedulesSurface interface {
	Set(extensionID, key string, schedule api.Schedule) error
	Remove(extensionID, key string) (bool, error)
	List(extensionID string) []api.ScheduleEntry
}

// serveSchedules answers the run-time schedules. Every operation needs the jobs declaration: a schedule is background
// work the extension starts without the user present.
func (h *Handler) serveSchedules(call protocol.ServiceCall) (any, error) {
	if h.deps.Schedules == nil {
		return nil, unavailable("schedules are not available in this build")
	}
	if err := h.require(api.CapabilityJobs); err != nil {
		return nil, err
	}
	id := h.manifest.ID
	switch call.Op {
	case protocol.OpSet:
		var args protocol.ScheduleSetArgs
		if err := decodeArgs(call.Args, &args); err != nil {
			return nil, err
		}
		if err := api.ValidateScheduleKey(args.Key); err != nil {
			return nil, invalid("%s", err)
		}
		if err := args.Schedule.Validate(); err != nil {
			return nil, invalid("%s", err)
		}
		return nil, h.deps.Schedules.Set(id, args.Key, args.Schedule)
	case protocol.OpRemove:
		var args protocol.ScheduleKeyArgs
		if err := decodeArgs(call.Args, &args); err != nil {
			return nil, err
		}
		return h.deps.Schedules.Remove(id, args.Key)
	case protocol.OpList:
		return h.deps.Schedules.List(id), nil
	}
	return nil, invalid("schedules has no operation %q", call.Op)
}
