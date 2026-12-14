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

func (s *session) isStarting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starting
}

func (s *session) beginStart(target string, optIns privacyOptIns) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starting, s.target, s.optIns = true, target, optIns
}

// setToAI says whether the dictation that starts now ends in a chat with AI instead of a paste.
func (s *session) setToAI(toAI bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.toAI = toAI
}

// takeToAI returns whether the dictation ends in a chat with AI, and forgets it.
func (s *session) takeToAI() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	toAI := s.toAI
	s.toAI = false
	return toAI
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
	s.screen = screen
}

// takeScreen returns the read of the screen words of the dictation that stops, and forgets it.
func (s *session) takeScreen() <-chan []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	screen := s.screen
	s.screen = nil
	return screen
}

// takeStart returns the app the dictation started in and the opt-ins it started with, and forgets them.
func (s *session) takeStart() (string, privacyOptIns) {
	s.mu.Lock()
	defer s.mu.Unlock()
	target, optIns := s.target, s.optIns
	s.target, s.optIns = "", privacyOptIns{}
	return target, optIns
}
