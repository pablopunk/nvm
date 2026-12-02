package app

import (
	"context"
	"errors"
	"time"

	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// Where the OS keeps the focus itself (macOS), the app the summon opened over must be in front again within
// frontAppWait of the palette hiding, checked every frontAppPoll.
const (
	frontAppWait = time.Second
	frontAppPoll = 25 * time.Millisecond
)

// selectionHandoff gives the keyboard to the app a summon opened over while the shared reader reads its selection,
// then presents the palette again with the same chat, scroll and composer. It is the selection.Handoff of the app.
type selectionHandoff struct {
	p *App
}

// WhileAway lends the palette's keyboard for read, and takes it back however read ends. A palette that is no longer
// presented over summon has no keyboard to lend for it.
func (h selectionHandoff) WhileAway(ctx context.Context, summon selection.Summon, read func() error) error {
	lease, lent := h.p.lendPaletteKeyboard(ctx, summon.Generation)
	if !lent {
		return selection.ErrSummonChanged
	}
	defer h.p.reclaimPaletteKeyboard(lease)
	if err := h.p.awaitSummonAppInFront(ctx, summon); err != nil {
		return err
	}
	return read()
}

// lentKeyboard is the UI thread's answer to a lend: the lease, and whether the palette was presented to lend it.
type lentKeyboard struct {
	lease palette.Lease
	ok    bool
}

// lendPaletteKeyboard hides the palette on the UI thread without ending its summon, and waits for it, or until ctx
// ends. The UI thread checks, right before it hides the palette, that ctx still lasts and that generation is still
// the running summon, so a read that was cancelled or outlived never hides a palette opened since.
func (p *App) lendPaletteKeyboard(ctx context.Context, generation uint64) (palette.Lease, bool) {
	if p.Palette == nil {
		return palette.Lease{}, false
	}
	done := make(chan lentKeyboard, 1)
	p.onUI(func() {
		if ctx.Err() != nil || !p.summons().IsCurrent(generation) {
			done <- lentKeyboard{}
			return
		}
		lease, ok := p.LendKeyboard()
		done <- lentKeyboard{lease: lease, ok: ok}
	})
	select {
	case result := <-done:
		return result.lease, result.ok
	case <-ctx.Done():
		safego.Go("selection.reclaim", func(context.Context) { p.reclaimWhenLent(done) })
		return palette.Lease{}, false
	}
}

// reclaimWhenLent takes back a keyboard lent after its caller stopped waiting, so the palette never stays hidden.
func (p *App) reclaimWhenLent(done <-chan lentKeyboard) {
	if result := <-done; result.ok {
		p.reclaimPaletteKeyboard(result.lease)
	}
}

// reclaimPaletteKeyboard presents the palette again as lease lent it, with the keyboard in its input.
func (p *App) reclaimPaletteKeyboard(lease palette.Lease) {
	p.onUI(func() { p.ReclaimKeyboard(lease) })
}

// awaitSummonAppInFront waits, where the OS keeps the focus itself, until the app the summon opened over is in front
// again, so the read reaches it and no other app. Where the palette has a focus port the reader gives the keyboard to
// the summon's window itself and checks it there.
func (p *App) awaitSummonAppInFront(ctx context.Context, summon selection.Summon) error {
	if p.focusOption() != nil || p.ports.Windows == nil || summon.App.PID <= 0 {
		return nil
	}
	deadline := p.ports.Clock.Now().Add(frontAppWait)
	for {
		front, found, err := p.ports.Windows.Frontmost(ctx)
		if errors.Is(err, platform.ErrUnsupported) || (err == nil && found && front.PID == summon.App.PID) {
			return nil
		}
		if !p.ports.Clock.Now().Before(deadline) {
			return selection.ErrSourceNotInFront
		}
		select {
		case <-p.ports.Clock.After(frontAppPoll):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
