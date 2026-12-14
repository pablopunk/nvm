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

// isBusy says whether a dictation is starting or stopping, when a key press does nothing.
func (s *session) isBusy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starting || s.stopping
}

// beginStart records the dictation that starts now.
func (s *session) beginStart(target string, optIns privacyOptIns, toAI bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting = true
	s.current = recording{target: target, optIns: optIns, toAI: toAI}
}

func (s *session) endStart() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting = false
}

// setScreen keeps the read of the screen words that started with the dictation, for its stop.
func (s *session) setScreen(screen <-chan []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current.screen = screen
}

// claimStop hands the recording to the one stop that claims it, and forgets it. ok is false while another stop runs,
// so two key presses never split one recording between them.
func (s *session) claimStop() (claimed recording, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return recording{}, false
	}
	s.stopping = true
	claimed, s.current = s.current, recording{}
	return claimed, true
}

func (s *session) endStop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopping = false
}
