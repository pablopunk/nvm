package toolservers

import "time"

// IdleStopAfter is how long a ready server with no queued or active call keeps running. The idle sweep stops it; the
// next call starts it again.
const IdleStopAfter = 10 * time.Minute

// beginUse counts one queued or active call of a generation and returns what ends it. Both ends mark the generation
// active, so the idle clock starts when its last call ends.
func (h *Host) beginUse(gen *generation) func() {
	h.mu.Lock()
	gen.users++
	gen.lastActive = h.deps.Clock.Now()
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		gen.users--
		gen.lastActive = h.deps.Clock.Now()
		h.mu.Unlock()
	}
}

// StopIdleServers retires every ready generation that has had no queued or active call for IdleStopAfter, and
// returns how many it stopped. The idle sweep job runs it on the scheduler.
func (h *Host) StopIdleServers() int {
	now := h.deps.Clock.Now()
	h.mu.Lock()
	var teardowns []func()
	for serverID, gen := range h.generations {
		if gen.state == generationReady && gen.users == 0 && now.Sub(gen.lastActive) >= IdleStopAfter {
			teardowns = append(teardowns, h.retireServerLocked(serverID))
		}
	}
	h.mu.Unlock()
	for _, teardown := range teardowns {
		teardown()
	}
	return len(teardowns)
}
