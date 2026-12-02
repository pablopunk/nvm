package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
)

// paletteSearchLimit is how many items one palette search returns, the best first.
const paletteSearchLimit = 20

// paletteHost is the palette catalog of the built-in AI's programs, which only the code-mode gate reaches. A search
// lists public metadata from the catalog; an open finds its item again, checks that its operation and revision did not
// change, and selects it on the page the user approved it from, as the user would.
type paletteHost struct {
	p *App
}

func (p *App) paletteHost() codemode.PaletteHost {
	return paletteHost{p: p}
}

var (
	errPaletteHidden        = errors.New("the palette is not showing; open it and ask again")
	errPalettePageLeft      = errors.New("the palette left the page this was allowed on; ask again")
	errPaletteTargetChanged = errors.New("this palette item changed since the search; search again and ask again")
)

// Search lists the items query finds, by title and declared keywords. It runs on the UI thread and builds no row.
func (h paletteHost) Search(ctx context.Context, query string) []codemode.PaletteHit {
	targets, answered := onUIValue(ctx, h.p.onUI, h.p.paletteTargets)
	if !answered {
		return nil
	}
	return bestPaletteHits(targets, strings.ToLower(strings.TrimSpace(query)))
}

// bestPaletteHits are the hits of the targets lq finds, the best first. An empty query lists them by title.
func bestPaletteHits(targets []paletteTarget, lq string) []codemode.PaletteHit {
	type scored struct {
		hit   codemode.PaletteHit
		score int
	}
	var found []scored
	for _, target := range targets {
		score := 1
		if lq != "" {
			score = commandTitleScore(target.hit.Item.Title, target.terms, false, lq)
		}
		if score > 0 {
			found = append(found, scored{target.hit, score})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score > found[j].score
		}
		return found[i].hit.Item.Title < found[j].hit.Item.Title
	})
	hits := make([]codemode.PaletteHit, 0, min(len(found), paletteSearchLimit))
	for _, one := range found[:min(len(found), paletteSearchLimit)] {
		hits = append(hits, one.hit)
	}
	return hits
}

// Prepare finds target again and binds the palette page showing now, where the user's question shows.
func (h paletteHost) Prepare(ctx context.Context, target codemode.PaletteTarget) (codemode.PaletteOpening, error) {
	type prepared struct {
		opening codemode.PaletteOpening
		err     error
	}
	answer, answered := onUIValue(ctx, h.p.onUI, func() prepared {
		opening, err := h.p.preparePaletteOpening(target)
		return prepared{opening, err}
	})
	if !answered {
		return codemode.PaletteOpening{}, fmt.Errorf("the palette did not answer in time: %w", ctx.Err())
	}
	return answer.opening, answer.err
}

// Open selects the prepared item, as the user would, on the page the user allowed it from.
func (h paletteHost) Open(ctx context.Context, opening codemode.PaletteOpening, prompt string) error {
	opened, answered := onUIValue(ctx, h.p.onUI, func() error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return h.p.openPaletteTarget(opening, prompt)
	})
	if !answered {
		return fmt.Errorf("the palette did not open %s in time: %w", opening.Item.Title, ctx.Err())
	}
	return opened
}

// preparePaletteOpening is the opening of target as the catalog lists it now. It runs on the UI thread.
func (p *App) preparePaletteOpening(bound codemode.PaletteTarget) (codemode.PaletteOpening, error) {
	if p.Palette == nil {
		return codemode.PaletteOpening{}, errPaletteHidden
	}
	presentation, visible := p.Palette.CurrentPageShowing()
	if !visible {
		return codemode.PaletteOpening{}, errPaletteHidden
	}
	target, err := p.unchangedPaletteTarget(bound)
	if err != nil {
		return codemode.PaletteOpening{}, err
	}
	return codemode.PaletteOpening{Item: target.hit.Item, Target: target.hit.Target, NavigationOnly: target.navigationOnly,
		Effect: target.effect, RunsExtensionCode: target.runsExtensionCode, Presentation: presentation}, nil
}

// unchangedPaletteTarget is the catalog's item bound names, while its operation and revision are the ones bound.
func (p *App) unchangedPaletteTarget(bound codemode.PaletteTarget) (paletteTarget, error) {
	current, found := p.findPaletteTarget(bound.Identity)
	if !found || current.hit.Target != bound {
		return paletteTarget{}, fmt.Errorf("%w: %w", errPaletteTargetChanged, api.ErrInvalidInput)
	}
	return current, nil
}

// openPaletteTarget runs the item's primary action on the approved page, after checking the item again. A palette the
// user dismissed or a page they left refuses, so nothing reopens a hidden palette. It runs on the UI thread.
func (p *App) openPaletteTarget(opening codemode.PaletteOpening, prompt string) error {
	presentation, bound := opening.Presentation.(palette.PageShowing)
	if p.Palette == nil || !bound || !p.Palette.StillPresents(presentation) {
		return fmt.Errorf("%w: %w", errPalettePageLeft, api.ErrInvalidInput)
	}
	target, err := p.unchangedPaletteTarget(opening.Target)
	if err != nil {
		return err
	}
	if prompt != "" && !target.hit.Item.TakesPrompt {
		return fmt.Errorf("%s takes no prompt: %w", target.hit.Item.Title, api.ErrInvalidInput)
	}
	action, err := p.paletteTargetAction(target, prompt)
	if err != nil {
		return err
	}
	p.Palette.RunAction(action)
	if p.Palette.Visible() {
		p.focusPanel()
	}
	return nil
}
