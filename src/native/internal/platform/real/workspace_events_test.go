package real

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const sharedStreamWatchdog = 5 * time.Second

// scriptedHelper is a helper stream a test feeds line by line. Each start is counted, and a run ends when its context
// ends or when the test stops it with an error.
type scriptedHelper struct {
	starts atomic.Int32
	lines  chan string
	stops  chan error
	ended  chan struct{}
}

func newScriptedHelper() *scriptedHelper {
	return &scriptedHelper{lines: make(chan string), stops: make(chan error, 1), ended: make(chan struct{}, 4)}
}

func (h *scriptedHelper) stream(ctx context.Context, _ string, _ []string, line func([]byte)) error {
	h.starts.Add(1)
	defer func() { h.ended <- struct{}{} }()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-h.stops:
			return err
		case text := <-h.lines:
			line([]byte(text))
		}
	}
}

func (h *scriptedHelper) send(t *testing.T, text string) {
	t.Helper()
	select {
	case h.lines <- text:
	case <-time.After(sharedStreamWatchdog):
		t.Fatal("the helper is not reading")
	}
}

func (h *scriptedHelper) awaitEnd(t *testing.T) {
	t.Helper()
	select {
	case <-h.ended:
	case <-time.After(sharedStreamWatchdog):
		t.Fatal("the helper did not stop")
	}
}

// lineCollector records the lines one subscriber gets.
type lineCollector struct {
	mu    sync.Mutex
	lines []string
}

func (c *lineCollector) add(line []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, string(line))
}

func (c *lineCollector) awaitLines(t *testing.T, want ...string) {
	t.Helper()
	deadline := time.Now().Add(sharedStreamWatchdog)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		got := slices.Clone(c.lines)
		c.mu.Unlock()
		if slices.Equal(got, want) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	t.Fatalf("lines = %v, want %v", c.lines, want)
}

func subscribeInBackground(s *sharedHelperStream, ctx context.Context, c *lineCollector) chan error {
	done := make(chan error, 1)
	go func() { done <- s.Subscribe(ctx, c.add) }()
	return done
}

// awaitSubscribers waits until the running helper serves count subscribers.
func awaitSubscribers(t *testing.T, s *sharedHelperStream, count int) {
	t.Helper()
	deadline := time.Now().Add(sharedStreamWatchdog)
	for s.subscriberCount() != count {
		if time.Now().After(deadline) {
			t.Fatalf("subscribers = %d, want %d", s.subscriberCount(), count)
		}
		time.Sleep(time.Millisecond)
	}
}

func rememberFront(line []byte) bool { return string(line) == "front:a" || string(line) == "front:b" }

func TestSharedHelperStreamRunsOneHelperForEverySubscriberAndReplaysTheFrontToLateOnes(t *testing.T) {
	helper := newScriptedHelper()
	shared := newSharedHelperStream("/helper", workspaceWatchArgs, helper.stream, rememberFront)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	first := &lineCollector{}
	subscribeInBackground(shared, ctx, first)
	helper.send(t, "front:a")
	helper.send(t, "launched:x")
	first.awaitLines(t, "front:a", "launched:x")

	late := &lineCollector{}
	subscribeInBackground(shared, ctx, late)
	late.awaitLines(t, "front:a")
	helper.send(t, "front:b")
	first.awaitLines(t, "front:a", "launched:x", "front:b")
	late.awaitLines(t, "front:a", "front:b")

	if got := helper.starts.Load(); got != 1 {
		t.Fatalf("helper started %d times, want once for both subscribers", got)
	}
}

func TestSharedHelperStreamStopsTheHelperWhenTheLastSubscriberLeaves(t *testing.T) {
	helper := newScriptedHelper()
	shared := newSharedHelperStream("/helper", workspaceWatchArgs, helper.stream, rememberFront)
	firstCtx, leaveFirst := context.WithCancel(context.Background())
	secondCtx, leaveSecond := context.WithCancel(context.Background())
	first, second := &lineCollector{}, &lineCollector{}
	firstDone := subscribeInBackground(shared, firstCtx, first)
	secondDone := subscribeInBackground(shared, secondCtx, second)
	awaitSubscribers(t, shared, 2)
	helper.send(t, "launched:x")
	first.awaitLines(t, "launched:x")
	second.awaitLines(t, "launched:x")

	leaveFirst()
	if err := <-firstDone; err != nil {
		t.Fatalf("a subscriber that left got %v, want nil", err)
	}
	helper.send(t, "launched:y")
	second.awaitLines(t, "launched:x", "launched:y")
	first.awaitLines(t, "launched:x")

	leaveSecond()
	if err := <-secondDone; err != nil {
		t.Fatalf("the last subscriber got %v, want nil", err)
	}
	helper.awaitEnd(t)
}

func TestSharedHelperStreamReportsAStopToEverySubscriberAndStartsAgainOnTheNext(t *testing.T) {
	helper := newScriptedHelper()
	shared := newSharedHelperStream("/helper", workspaceWatchArgs, helper.stream, rememberFront)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first, second := &lineCollector{}, &lineCollector{}
	firstDone := subscribeInBackground(shared, ctx, first)
	secondDone := subscribeInBackground(shared, ctx, second)
	awaitSubscribers(t, shared, 2)
	helper.send(t, "front:a")
	first.awaitLines(t, "front:a")
	second.awaitLines(t, "front:a")

	stopped := errors.New("helper crashed")
	helper.stops <- stopped
	for _, done := range []chan error{firstDone, secondDone} {
		if err := <-done; !errors.Is(err, stopped) {
			t.Fatalf("err = %v, want the helper's stop", err)
		}
	}
	helper.awaitEnd(t)

	again := &lineCollector{}
	subscribeInBackground(shared, ctx, again)
	helper.send(t, "launched:z")
	again.awaitLines(t, "launched:z")
	if got := helper.starts.Load(); got != 2 {
		t.Fatalf("helper started %d times, want a new run after the stop", got)
	}
}

// TestTheFirstSubscriberGetsTheHelpersFirstLine starts a helper that prints at once, before any read the test could
// race with: the subscriber that started it is installed before the helper runs.
func TestTheFirstSubscriberGetsTheHelpersFirstLine(t *testing.T) {
	printsAtOnce := func(ctx context.Context, _ string, _ []string, line func([]byte)) error {
		line([]byte("launched:first"))
		<-ctx.Done()
		return nil
	}
	shared := newSharedHelperStream("/helper", workspaceWatchArgs, printsAtOnce, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first := &lineCollector{}
	subscribeInBackground(shared, ctx, first)
	first.awaitLines(t, "launched:first")
}

// TestANewSubscriberWaitsForTheStoppingHelperToExit holds a cancelled helper in its exit, as a slow process would, and
// checks that the next subscriber starts its helper only after that one exited.
func TestANewSubscriberWaitsForTheStoppingHelperToExit(t *testing.T) {
	var running, maxRunning, starts atomic.Int32
	releaseExit := make(chan struct{})
	slowExit := func(ctx context.Context, _ string, _ []string, _ func([]byte)) error {
		starts.Add(1)
		if now := running.Add(1); now > maxRunning.Load() {
			maxRunning.Store(now)
		}
		defer running.Add(-1)
		<-ctx.Done()
		if starts.Load() == 1 {
			<-releaseExit
		}
		return nil
	}
	shared := newSharedHelperStream("/helper", workspaceWatchArgs, slowExit, nil)
	firstCtx, leaveFirst := context.WithCancel(context.Background())
	firstDone := subscribeInBackground(shared, firstCtx, &lineCollector{})
	awaitSubscribers(t, shared, 1)
	leaveFirst()
	<-firstDone

	secondCtx, leaveSecond := context.WithCancel(context.Background())
	defer leaveSecond()
	subscribeInBackground(shared, secondCtx, &lineCollector{})
	time.Sleep(20 * time.Millisecond)
	if got := starts.Load(); got != 1 {
		t.Fatalf("helper started %d times while the first was still exiting, want 1", got)
	}
	close(releaseExit)
	deadline := time.Now().Add(sharedStreamWatchdog)
	for starts.Load() != 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := starts.Load(); got != 2 || maxRunning.Load() != 1 {
		t.Fatalf("starts = %d, most running at once = %d, want 2 and 1", got, maxRunning.Load())
	}
}
