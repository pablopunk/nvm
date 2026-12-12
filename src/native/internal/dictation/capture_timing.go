package dictation

import "time"

// logSlowStart separates the time spent opening capture from the wait for usable input.
func (s *Service) logSlowStart(id string, started, opened time.Time) {
	if s.cfg.Clock == nil || s.cfg.Warn == nil {
		return
	}
	ready := s.cfg.Clock.Now()
	if ready.Sub(started) >= 500*time.Millisecond {
		s.cfg.Warn("dictation.slow-start", map[string]any{
			"id": id, "openMs": opened.Sub(started).Milliseconds(), "readyMs": ready.Sub(opened).Milliseconds(),
		})
	}
}

// captureGapLimit is how much shorter than the time the user held a dictation its audio may be before the gap is logged.
const captureGapLimit = time.Second

// checkCaptureCovered logs a dictation whose audio is shorter than the time between its start and Stop, which means
// the microphone stopped delivering partway and the words after that were never heard.
func (s *Service) checkCaptureCovered(op *operation) {
	if s.cfg.Clock == nil {
		return
	}
	held := s.cfg.Clock.Now().Sub(op.capturing)
	audio := time.Duration(op.frames*FrameMillis) * time.Millisecond
	if held-audio > captureGapLimit && s.cfg.Warn != nil {
		s.cfg.Warn("dictation.capture-gap", map[string]any{"heldMs": held.Milliseconds(), "audioMs": audio.Milliseconds(), "id": op.id})
	}
}
