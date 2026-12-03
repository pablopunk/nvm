package real

import (
	"context"
	"sync"
)

// workspaceWatchArgs is the helper subcommand that observes the workspace: it prints one record for the app in front
// when it starts, then one for each app that comes to the front, starts or quits, until it is stopped. It needs no
// Accessibility access.
var workspaceWatchArgs = []string{"frontmost", "watch"}

// helperLineSubscription calls line with each line of a shared helper stream until ctx ends or the stream stops. It
// returns nil only when ctx ended.
type helperLineSubscription func(ctx context.Context, line func([]byte)) error

// sharedHelperStream runs one helper for every subscriber of it: the first subscriber starts the helper and the last
// one to leave stops it. Each line reaches every subscriber, in order and one call at a time. The line remember
// accepts is kept and replayed to each later subscriber first, so one that joins a running helper still learns the
// state the helper printed when it started (such as the app in front). At most one helper runs at a time: a subscriber
// that arrives while the last one is still exiting waits for it to exit before it starts the next.
type sharedHelperStream struct {
	binary   string
	args     []string
	stream   helperLineStream
	remember func(line []byte) bool

	mu      sync.Mutex
	current *sharedHelperRun
}

// sharedHelperRun is one run of the helper and the subscribers it serves.
type sharedHelperRun struct {
	cancel context.CancelFunc
	done   chan struct{}
	// stopping and err are written under the stream's mu; err is read only after done is closed.
	stopping bool
	err      error

	// deliver is held while lines reach subscribers and while subscribers join or leave, so a subscriber never sees a
	// line after it left, and a joining one gets the remembered line before any newer one.
	deliver     sync.Mutex
	subscribers map[*func([]byte)]struct{}
	remembered  []byte
}

func newSharedHelperStream(binary string, args []string, stream helperLineStream, remember func([]byte) bool) *sharedHelperStream {
	return &sharedHelperStream{binary: binary, args: args, stream: stream, remember: remember}
}

// Subscribe calls line with each line of the helper until ctx ends or the helper stops. It returns nil when ctx ended
// and why the helper stopped otherwise; every subscriber of that run gets the same error and may subscribe again,
// which starts a new helper.
func (s *sharedHelperStream) Subscribe(ctx context.Context, line func([]byte)) error {
	run, err := s.join(ctx, &line)
	if run == nil {
		return err
	}
	defer s.leave(run, &line)
	select {
	case <-ctx.Done():
		return nil
	case <-run.done:
		if ctx.Err() != nil {
			return nil
		}
		return run.err
	}
}

// join adds line to the running helper, or starts one with line already subscribed, so it never misses the first
// line. A helper that is stopping is waited for first. It returns no run when ctx ended while waiting.
func (s *sharedHelperStream) join(ctx context.Context, line *func([]byte)) (*sharedHelperRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.current != nil && s.current.stopping {
		stopping := s.current
		s.mu.Unlock()
		select {
		case <-stopping.done:
		case <-ctx.Done():
			s.mu.Lock()
			return nil, nil
		}
		s.mu.Lock()
	}
	if s.current == nil {
		return s.startLocked(line), nil
	}
	run := s.current
	run.deliver.Lock()
	defer run.deliver.Unlock()
	run.subscribers[line] = struct{}{}
	if run.remembered != nil {
		(*line)(run.remembered)
	}
	return run, nil
}

// leave removes line from run and stops the helper when no subscriber is left. The run stays current until the helper
// has exited, so the next subscriber does not start a second helper beside it.
func (s *sharedHelperStream) leave(run *sharedHelperRun, line *func([]byte)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run.deliver.Lock()
	delete(run.subscribers, line)
	empty := len(run.subscribers) == 0
	run.deliver.Unlock()
	if empty {
		run.stopping = true
		run.cancel()
	}
}

// startLocked starts a helper run that serves first from its first line. The caller holds s.mu.
func (s *sharedHelperStream) startLocked(first *func([]byte)) *sharedHelperRun {
	ctx, cancel := context.WithCancel(context.Background())
	run := &sharedHelperRun{cancel: cancel, done: make(chan struct{}), subscribers: map[*func([]byte)]struct{}{first: {}}}
	s.current = run
	go s.runHelper(ctx, run)
	return run
}

// runHelper runs the helper until it stops, then forgets the run and wakes its subscribers.
func (s *sharedHelperStream) runHelper(ctx context.Context, run *sharedHelperRun) {
	err := s.stream(ctx, s.binary, s.args, func(line []byte) { s.deliverLine(run, line) })
	if err == nil {
		err = errHelperStreamEnded
	}
	s.mu.Lock()
	run.err, run.stopping = err, true
	if s.current == run {
		s.current = nil
	}
	s.mu.Unlock()
	run.cancel()
	close(run.done)
}

// deliverLine hands one line to every subscriber of run, remembering it first when it is state to replay.
func (s *sharedHelperStream) deliverLine(run *sharedHelperRun, line []byte) {
	run.deliver.Lock()
	defer run.deliver.Unlock()
	if s.remember != nil && s.remember(line) {
		run.remembered = append([]byte(nil), line...)
	}
	for subscriber := range run.subscribers {
		(*subscriber)(line)
	}
}

// subscriberCount is how many subscribers the current helper run serves, or zero when none runs.
func (s *sharedHelperStream) subscriberCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return 0
	}
	s.current.deliver.Lock()
	defer s.current.deliver.Unlock()
	return len(s.current.subscribers)
}
