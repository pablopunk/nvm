package dictation

import (
	"context"
	"time"
)

// RecoverMute gives the output back its state when the last run stopped in the middle of a dictation.
func (e *Engine) RecoverMute() error {
	e.muteMu.Lock()
	defer e.muteMu.Unlock()
	if e.cfg.Muter == nil || e.lease != nil {
		return nil
	}
	return e.cfg.Muter.RecoverAfterCrash()
}

func (e *Engine) muteWhenReady(ctx context.Context) {
	done := make(chan struct{})
	e.service.cfg.Background("dictation.mute", func() {
		defer close(done)
		e.beginMute(ctx)
	})
	select {
	case <-done:
		e.watchMuteRoute(ctx)
	case <-ctx.Done():
	}
}

func (e *Engine) beginMute(ctx context.Context) {
	e.muteMu.Lock()
	defer e.muteMu.Unlock()
	if e.muteClosed || ctx.Err() != nil {
		return
	}
	// A cancelled capture may still be on its way to restore. Restore its lease before muting for this one.
	e.restoreMuteLocked()
	lease, err := e.cfg.Muter.Begin()
	if err != nil {
		e.warn("dictation.mute-failed", err)
	}
	e.muteCtx, e.lease = ctx, lease
}

func (e *Engine) restoreMute(ctx context.Context) {
	e.muteMu.Lock()
	defer e.muteMu.Unlock()
	if e.muteCtx == ctx {
		e.restoreMuteLocked()
	}
}

func (e *Engine) restoreMuteLocked() {
	lease := e.lease
	e.muteCtx, e.lease = nil, nil
	if err := lease.Restore(); err != nil {
		e.warn("dictation.unmute-failed", err)
	}
}

func (e *Engine) watchMuteRoute(ctx context.Context) {
	e.muteMu.Lock()
	tracksDefault := e.muteCtx == ctx && e.lease.TracksDefault()
	e.muteMu.Unlock()
	if !tracksDefault || e.cfg.Clock == nil {
		return
	}
	e.service.cfg.Background("dictation.mute-route", func() {
		ticker := e.cfg.Clock.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C():
				e.refreshMuteRoute(ctx)
			}
		}
	})
}

func (e *Engine) refreshMuteRoute(ctx context.Context) {
	e.muteMu.Lock()
	defer e.muteMu.Unlock()
	if e.muteClosed || e.muteCtx != ctx || ctx.Err() != nil {
		return
	}
	if err := e.lease.Refresh(); err != nil {
		e.warn("dictation.mute-route-failed", err)
	}
}

// Shutdown cancels dictation and restores output before the desktop event loop stops.
func (e *Engine) Shutdown() error {
	e.muteMu.Lock()
	e.muteClosed = true
	e.muteMu.Unlock()
	e.service.Cancel()
	return e.RecoverMute()
}
