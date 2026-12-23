package extview

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// invokeRefresh marks host-owned refreshes so the command can revalidate its snapshot.
func (s *Session) invokeRefresh(ref api.ActionRef, done func(api.Result, *api.Failure)) {
	if s.dismissed {
		return
	}
	in := api.Invocation{Ref: ref, Installation: s.installationIdentity, AwaitInitialView: true, ProtectSnapshot: s.snapshotRef != nil, Launch: api.LaunchContext{Refresh: true, Reason: "refresh"}}
	if s.snapshotRef != nil {
		var version uint64
		paths := s.snapshotSourcePaths
		if s.deps.CommandSnapshots != nil {
			version = s.deps.CommandSnapshots.Version(s.snapshotIdentity, *s.snapshotRef)
			if paths == nil {
				paths = s.deps.CommandSnapshots.SnapshotPaths(s.snapshotIdentity, *s.snapshotRef)
			}
		}
		in.OnSnapshotDenied = s.snapshotDenialHandler(paths, version)
	}
	if s.deps.InvokeRefresh != nil {
		ctx, cancel := context.WithCancel(s.workContext)
		s.cancelRefresh = cancel
		s.deps.InvokeRefresh(ctx, s.extID, in, func(result api.Result, failure *api.Failure) {
			cancel()
			done(result, failure)
		})
		return
	}
	if s.deps.Invoke == nil {
		done(api.Result{}, &api.Failure{Code: api.CodeUnavailable, Message: unavailableMessage})
		return
	}
	s.deps.Invoke(s.extID, in, done)
}
