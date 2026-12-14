package dictation

// privacyOptIns are the choices that send the user's words or screen text to Fast AI, or leave the transcript on the
// clipboard.
type privacyOptIns struct {
	cleanWithAI     bool
	screenText      bool
	keepOnClipboard bool
}

// optInsOf reads the opt-ins from the settings. AI cleaning, and the screen text it reads, need an account that can
// use AI.
func optInsOf(settings Settings, aiAvailable bool) privacyOptIns {
	cleanWithAI := settings.CleanupWithAI && aiAvailable
	return privacyOptIns{
		cleanWithAI:     cleanWithAI,
		screenText:      cleanWithAI && settings.UseScreenContext,
		keepOnClipboard: settings.CopyToClipboard,
	}
}

// stillOnIn keeps each opt-in that was on at the start only while it is on now, so turning one off applies at once and
// turning one on waits for the next dictation.
func (started privacyOptIns) stillOnIn(now privacyOptIns) privacyOptIns {
	return privacyOptIns{
		cleanWithAI:     started.cleanWithAI && now.cleanWithAI,
		screenText:      started.screenText && now.screenText,
		keepOnClipboard: started.keepOnClipboard && now.keepOnClipboard,
	}
}

// recording is what a dictation carries from its start to its stop: the app it started in, the opt-ins it started
// with, whether it ends in a chat with AI, and the read of the screen words that started with it.
type recording struct {
	target string
	optIns privacyOptIns
	toAI   bool
	screen <-chan []string
}

// beginToggle claims the dictation key for one press until endToggle, so the press that starts a recording and the
// press that stops it never overlap with another: a key pressed while the microphone opens, or while a dictation
// stops, does nothing, and a stop always ends the recording it found running. ok is false while another press runs.
func (s *session) beginToggle() (ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.toggling {
		return false
	}
	s.toggling = true
	return true
}

func (s *session) endToggle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.toggling = false
}

// beginRecording records the dictation that starts now.
func (s *session) beginRecording(target string, optIns privacyOptIns, toAI bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = recording{target: target, optIns: optIns, toAI: toAI}
}

// setScreen keeps the read of the screen words that started with the dictation, for its stop.
func (s *session) setScreen(screen <-chan []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current.screen = screen
}

// takeRecording returns the recording that stops, and forgets it.
func (s *session) takeRecording() recording {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := s.current
	s.current = recording{}
	return taken
}
