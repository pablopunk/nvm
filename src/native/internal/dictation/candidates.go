package dictation

import (
	"cmp"
	"context"
	"errors"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// microphone is one input a dictation may record from. id is what Open takes ("" for the system default), key names
// the physical device, so the system default and the device it stands for count once, and title is what it is called.
type microphone struct {
	id, key, title string
	transport      platform.InputTransport
}

// microphoneOrder is the user's microphones by priority for one dictation. It remembers which of them failed in this
// dictation, so the next try goes to the one after, and which one records now, so a hiccup reopens it first. The system
// default always ends the order, so a dictation is never refused while some microphone works. It is safe for
// concurrent use: the start, the capture and the readiness wait all ask it.
type microphoneOrder struct {
	mu  sync.Mutex
	ids []string
	// failed holds the keys of the microphones that failed, failedIDs the ids they were opened by.
	failed    map[string]bool
	failedIDs map[string]bool
	current   microphone
	opened    bool
	// devices is the last device list read, and listed whether it could be read.
	devices []platform.MicrophoneDevice
	listed  bool
}

// newMicrophoneOrder takes the ids by priority; "default" and "" both name the system default.
func newMicrophoneOrder(ids []string) *microphoneOrder {
	seen := map[string]bool{}
	order := make([]string, 0, len(ids)+1)
	for _, id := range append(append([]string(nil), ids...), "") {
		id = microphoneID(id)
		if !seen[id] {
			seen[id] = true
			order = append(order, id)
		}
	}
	return &microphoneOrder{ids: order, failed: map[string]bool{}, failedIDs: map[string]bool{}}
}

// toTry lists the microphones to open, best first: the one recording now when it has not failed, then the order. With
// a device list, ids that are not listed are left out; without one, every id is tried. Microphones that failed in this
// dictation are left out until none is left, when they are all tried again.
func (o *microphoneOrder) toTry(devices []platform.MicrophoneDevice, listed bool) []microphone {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.devices, o.listed = devices, listed
	if out := o.toTryLocked(devices, listed); len(out) > 0 {
		return out
	}
	clear(o.failed)
	clear(o.failedIDs)
	return o.toTryLocked(devices, listed)
}

func (o *microphoneOrder) toTryLocked(devices []platform.MicrophoneDevice, listed bool) []microphone {
	ids := o.ids
	if o.opened {
		ids = append([]string{o.current.id}, ids...)
	}
	seen := map[string]bool{}
	var out []microphone
	for _, id := range ids {
		mic, ok := resolveMicrophone(devices, listed, id)
		if !ok || seen[mic.key] || o.failed[mic.key] {
			continue
		}
		seen[mic.key] = true
		out = append(out, mic)
	}
	return out
}

// resolveMicrophone names id among devices. The system default is always there; another id only when it is listed, or
// when the list could not be read.
func resolveMicrophone(devices []platform.MicrophoneDevice, listed bool, id string) (microphone, bool) {
	for _, device := range devices {
		if id == "" && device.Default || id != "" && device.ID == id {
			return microphone{id: id, key: device.ID, title: device.Title, transport: device.InputTransport}, true
		}
	}
	return microphone{id: id, key: id}, id == "" || !listed
}

// use records mic as the one recording now, and returns the one it replaces, if any.
func (o *microphoneOrder) use(mic microphone) (previous microphone, switched bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	previous, switched = o.current, o.opened && o.current.key != mic.key
	o.current, o.opened = mic, true
	return previous, switched
}

// fail marks mic as failed for the rest of this dictation.
func (o *microphoneOrder) fail(mic microphone) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.failed[mic.key] = true
	o.failedIDs[mic.id] = true
}

// failCurrent marks the microphone recording now as failed, so the next open goes to the one after it.
func (o *microphoneOrder) failCurrent() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.opened {
		o.failed[o.current.key] = true
		o.failedIDs[o.current.id] = true
	}
}

// hasAlternative reports whether a microphone other than the one recording now is left to try in this dictation, as
// far as the last device list tells.
func (o *microphoneOrder) hasAlternative() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, id := range o.ids {
		mic, ok := resolveMicrophone(o.devices, o.listed, id)
		if ok && mic.key != o.current.key && !o.failed[mic.key] && !o.failedIDs[id] {
			return true
		}
	}
	return false
}

// openFirstMicrophone reads the device list once and opens the first microphone of order that opens. A microphone that
// does not open is marked failed and the next one is tried at once; a refusal or a cancellation ends the pass, since no
// other microphone would be let in either. When none opens, the first one's failure is returned.
func (s *Service) openFirstMicrophone(ctx context.Context, order *microphoneOrder) (platform.MicrophoneStream, microphone, error) {
	devices, listErr := s.cfg.Microphone.Devices()
	if listErr != nil {
		s.warn("dictation.devices-failed", listErr)
	}
	var firstErr error
	for _, mic := range order.toTry(devices, listErr == nil) {
		stream, err := s.cfg.Microphone.Open(ctx, mic.id, Format())
		if err == nil {
			return stream, mic, nil
		}
		if ctx.Err() != nil || errors.Is(err, platform.ErrDenied) {
			return nil, microphone{}, err
		}
		s.warnMicrophone("dictation.device-fallback", mic, err)
		order.fail(mic)
		firstErr = cmp.Or(firstErr, err)
	}
	return nil, microphone{}, cmp.Or(firstErr, platform.ErrNotFound)
}

// useMicrophone makes mic the one op records from: its readiness wait starts over when it needs one and op is not ready
// yet, and a switch from another microphone is logged. Only the start, before the capture runs, and the capture
// goroutine call it.
func (s *Service) useMicrophone(op *operation, mic microphone) {
	if previous, switched := op.order.use(mic); switched {
		s.warnSwitch(previous, mic)
	}
	if op.readyClosed {
		return
	}
	op.tracker = nil
	if mic.transport == platform.InputTransportBluetooth || mic.transport == "" && NeedsBluetoothReadiness(mic.title) {
		op.tracker = &readinessTracker{}
	}
}

// reopenMicrophone opens a microphone again for a capture whose stream ended: the one it recorded from first, then the
// order.
func (s *Service) reopenMicrophone(ctx context.Context, op *operation) (platform.MicrophoneStream, error) {
	stream, mic, err := s.openFirstMicrophone(ctx, op.order)
	if err != nil {
		return nil, err
	}
	s.useMicrophone(op, mic)
	return stream, nil
}

func (s *Service) warnMicrophone(event string, mic microphone, err error) {
	if s.cfg.Warn != nil {
		s.cfg.Warn(event, map[string]any{"error": err.Error(), "device": mic.title})
	}
}

func (s *Service) warnSwitch(from, to microphone) {
	if s.cfg.Warn != nil {
		s.cfg.Warn("dictation.device-switch", map[string]any{"from": from.title, "to": to.title})
	}
}
