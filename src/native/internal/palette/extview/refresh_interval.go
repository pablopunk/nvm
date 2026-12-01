package extview

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// startInterval runs the refresh every IntervalMs while the page is active, on the UI thread. It runs once at a time.
func (s *Session) startInterval() {
	interval := s.refreshInterval()
	if interval <= 0 || s.deps.Clock == nil || s.stopInterval != nil || s.inactive || s.dismissed {
		return
	}
	stop := make(chan struct{})
	s.stopInterval = stop
	ticker := s.deps.Clock.NewTicker(interval)
	safego.Go("extview.refresh-interval", func(context.Context) {
		tickUntilStopped(ticker, stop, func() { s.onUI(s.refreshNow) })
	})
}

func tickUntilStopped(ticker platform.Ticker, stop <-chan struct{}, tick func()) {
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C():
			tick()
		}
	}
}

func (s *Session) stopIntervalTicker() {
	if s.stopInterval != nil {
		close(s.stopInterval)
		s.stopInterval = nil
	}
}

// followPageActivity ties a polling page's refresh to the page being the active one. A chat keeps its own ticks, since
// its reply streams while the palette is hidden.
func (s *Session) followPageActivity(page *palette.View) {
	if s.view.Kind != api.ViewChat && page.OnActive == nil {
		page.OnActive = s.setPageActive
	}
}

// setPageActive stops a polling page's refresh while the page is covered or hidden, and drops the refresh in flight. A
// page that is active again polls again, and refreshes at once to catch up.
func (s *Session) setPageActive(active bool) {
	wasInactive := s.inactive
	s.inactive = !active
	if s.dismissed || s.refreshInterval() <= 0 {
		return
	}
	if !active {
		s.stopIntervalTicker()
		s.cancelInFlightRefresh()
		return
	}
	if wasInactive {
		s.startInterval()
		s.refreshNow()
	}
}

// cancelInFlightRefresh cancels the refresh that runs now, so its result never changes the page.
func (s *Session) cancelInFlightRefresh() {
	if !s.refreshing {
		return
	}
	s.refreshGeneration++
	s.refreshing, s.refreshPending, s.manualRefreshHost = false, false, nil
	if s.cancelRefresh != nil {
		s.cancelRefresh()
		s.cancelRefresh = nil
	}
}

// followRefreshInterval starts or stops the ticks after the view was replaced: a view with no refresh any more, such as
// a settings page whose download ended, stops polling.
func (s *Session) followRefreshInterval() {
	if s.refreshInterval() <= 0 {
		s.stopIntervalTicker()
		return
	}
	s.startInterval()
}
