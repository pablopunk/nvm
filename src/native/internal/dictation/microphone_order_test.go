package dictation

import (
	"cmp"
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// scriptedStreams is a microphone whose every device has its own script: each open of a device takes the next stream
// queued for it, and a device with nothing queued opens a stream that ends at once.
type scriptedStreams struct {
	*fake.Microphone
	mu      sync.Mutex
	streams map[string][]platform.MicrophoneStream
	refuse  map[string]error
	opened  []string
}

func newScriptedStreams(h harness, devices ...platform.MicrophoneDevice) *scriptedStreams {
	h.mic.SetDevices(devices...)
	m := &scriptedStreams{Microphone: h.mic, streams: map[string][]platform.MicrophoneStream{}, refuse: map[string]error{}}
	h.service.cfg.Microphone = m
	return m
}

func (m *scriptedStreams) queue(id string, stream platform.MicrophoneStream) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.streams[id] = append(m.streams[id], stream)
}

func (m *scriptedStreams) Open(_ context.Context, id string, _ platform.AudioFormat) (platform.MicrophoneStream, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.refuse[id]; err != nil {
		return nil, err
	}
	m.opened = append(m.opened, id)
	queued := m.streams[id]
	if len(queued) == 0 {
		return &failingStream{fault: io.EOF}, nil
	}
	m.streams[id] = queued[1:]
	return queued[0], nil
}

func (m *scriptedStreams) openedIDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.opened)
}

// soundStream delivers samples, then ends cleanly unless it is told to fail with fault.
func soundStream(samples []int16, fault error) *failingStream {
	return &failingStream{samples: samples, fault: cmp.Or(fault, io.EOF)}
}

var (
	usbMic     = platform.MicrophoneDevice{ID: "usb", Title: "USB Mic"}
	builtInMic = platform.MicrophoneDevice{ID: "built-in", Title: "Built-in Microphone", Default: true}
	airPodsMic = platform.MicrophoneDevice{ID: "airpods", Title: "AirPods Pro"}
)

// missingMic is a remembered microphone that is not connected.
const missingMic = "studio"

func someSpeech() []int16 { return frames(10, 9000) }

func startOrder(h harness, ids ...string) error { return h.service.StartOn(h.transcriber, ids, nil) }

func stopOrFatal(t *testing.T, h harness) {
	t.Helper()
	if _, err := h.service.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

func TestTheFirstListedMicrophoneOfTheOrderRecords(t *testing.T) {
	h := newHarness(t)
	mic := newScriptedStreams(h, usbMic, builtInMic)
	mic.queue("usb", soundStream(someSpeech(), nil))
	if err := startOrder(h, missingMic, "usb", "default"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	stopOrFatal(t, h)
	if got := mic.openedIDs(); !slices.Equal(got, []string{"usb"}) {
		t.Fatalf("opened %v, want the first listed microphone only; an unlisted one is never opened", got)
	}
}

func TestAMicrophoneThatEndsBeforeItsFirstFrameGivesWayToTheNext(t *testing.T) {
	h := newHarness(t)
	h.transcriber.texts = []string{"from the built-in microphone"}
	mic := newScriptedStreams(h, usbMic, builtInMic)
	mic.queue("", soundStream(someSpeech(), nil))
	if err := startOrder(h, "usb", "default"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	text, err := h.service.Stop()
	if err != nil || text != "from the built-in microphone" {
		t.Fatalf("Stop = %q, %v; want the next microphone's words", text, err)
	}
	if got := mic.openedIDs(); !slices.Equal(got, []string{"usb", ""}) {
		t.Fatalf("opened %v, want the USB microphone, then the system default", got)
	}
}

func TestAMicrophoneThatDoesNotOpenGivesWayWithoutWaiting(t *testing.T) {
	h := newHarness(t)
	var waits int
	h.service.cfg.Retry.Sleep = func(ctx context.Context, _ time.Duration) error { waits++; return ctx.Err() }
	mic := newScriptedStreams(h, usbMic, builtInMic)
	mic.refuse["usb"] = platform.ErrNotFound
	mic.queue("", soundStream(someSpeech(), nil))
	if err := startOrder(h, "usb", "default"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	stopOrFatal(t, h)
	if waits != 0 {
		t.Fatalf("waited %d times, want the next microphone tried at once", waits)
	}
}

func TestARefusalStopsTheOrder(t *testing.T) {
	h := newHarness(t)
	mic := newScriptedStreams(h, usbMic, builtInMic)
	mic.refuse["usb"] = platform.ErrDenied
	if err := startOrder(h, "usb", "default"); !errors.Is(err, platform.ErrDenied) {
		t.Fatalf("Start = %v, want the refusal", err)
	}
	if got := mic.openedIDs(); len(got) != 0 {
		t.Fatalf("opened %v, want nothing after a refusal", got)
	}
}

func TestAMicrophoneThatNeverBecomesReadyGivesWayToTheNext(t *testing.T) {
	h := newHarness(t)
	h.service.cfg.ReadyTimeout = 5 * time.Millisecond
	mic := newScriptedStreams(h, airPodsMic, builtInMic)
	mic.queue("airpods", &hangingStream{closed: make(chan struct{})})
	mic.queue("", soundStream(someSpeech(), nil))
	if err := startOrder(h, "airpods", "default"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	stopOrFatal(t, h)
	if got := mic.openedIDs(); !slices.Equal(got, []string{"airpods", ""}) {
		t.Fatalf("opened %v, want the AirPods, then the system default", got)
	}
}

func TestAHiccupReopensTheSameMicrophoneAndKeepsBothSidesOfIt(t *testing.T) {
	h := newHarness(t)
	h.transcriber.texts = []string{"all of it"}
	recorder := newFakeRecorder()
	h.service.cfg.Recorder = recorder
	mic := newScriptedStreams(h, usbMic, builtInMic)
	before := frames(4, 9000)
	before = append(before, frames(1, 9000)[:samplesPerFrame/2]...) // a partial frame when the stream fails
	mic.queue("usb", soundStream(before, errors.New("the microphone stopped")))
	mic.queue("usb", soundStream(frames(4, 9000), nil))
	if err := startOrder(h, "usb", "default"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	<-currentOperation(h.service).done
	op := currentOperation(h.service)
	text, err := h.service.Stop()
	if err != nil || text != "all of it" {
		t.Fatalf("Stop = %q, %v", text, err)
	}
	if got := mic.openedIDs(); !slices.Equal(got, []string{"usb", "usb"}) {
		t.Fatalf("opened %v, want the USB microphone again, not the next one", got)
	}
	if op.frames != 9 {
		t.Fatalf("recorded %d frames, want the 4 before the hiccup, the 4 after and the half frame between", op.frames)
	}
}

func TestTheDefaultCountsOnceWithTheMicrophoneItStandsFor(t *testing.T) {
	h := newHarness(t)
	h.service.cfg.Retry.Attempts = 1
	mic := newScriptedStreams(h, usbMic, builtInMic)
	if err := startOrder(h, "built-in", "default"); err == nil {
		_, _ = h.service.Stop()
	}
	if got := mic.openedIDs(); !slices.Equal(got, []string{"built-in"}) {
		t.Fatalf("opened %v, want the built-in microphone once: the default is the same device", got)
	}
}

func TestACancelWhileTheMicrophoneSwitchesKeepsTheAudio(t *testing.T) {
	h := newHarness(t)
	recorder := newFakeRecorder()
	h.service.cfg.Recorder = recorder
	h.service.cfg.ReadyTimeout = time.Hour
	mic := newScriptedStreams(h, airPodsMic, builtInMic)
	mic.queue("airpods", soundStream(frames(2, 9000), errors.New("the headset switched profile")))
	mic.queue("airpods", &hangingStream{closed: make(chan struct{})})
	started := make(chan error, 1)
	go func() { started <- startOrder(h, "airpods", "default") }()
	waitFor(t, func() bool { return len(mic.openedIDs()) == 2 }, "the AirPods to open again")
	h.service.Cancel()
	if err := <-started; !errors.Is(err, ErrCancelled) {
		t.Fatalf("Start = %v, want the cancellation", err)
	}
	if len(recorder.savedIDs()) != 1 {
		t.Fatalf("kept %d recordings, want the sound heard before the cancel", len(recorder.savedIDs()))
	}
}

func TestARefusalWhileReadingIsWhatTheStartReports(t *testing.T) {
	h := newHarness(t)
	mic := newScriptedStreams(h, builtInMic)
	mic.queue("", soundStream(nil, platform.ErrDenied))
	if err := startOrder(h, "default"); !errors.Is(err, platform.ErrDenied) {
		t.Fatalf("Start = %v, want the refusal the stream read, not ErrNotReady", err)
	}
}
