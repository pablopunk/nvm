package child

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// remoteSchedules registers recurring runs of the extension's own actions in the host.
type remoteSchedules struct {
	link *hostLink
}

func (s remoteSchedules) Set(key string, schedule api.Schedule) error {
	return s.link.Call(protocol.ServiceSchedules, protocol.OpSet, protocol.ScheduleSetArgs{Key: key, Schedule: schedule}, nil)
}

func (s remoteSchedules) Remove(key string) (bool, error) {
	var removed bool
	err := s.link.Call(protocol.ServiceSchedules, protocol.OpRemove, protocol.ScheduleKeyArgs{Key: key}, &removed)
	return removed, err
}

func (s remoteSchedules) List() ([]api.ScheduleEntry, error) {
	var entries []api.ScheduleEntry
	err := s.link.Call(protocol.ServiceSchedules, protocol.OpList, nil, &entries)
	return entries, err
}
