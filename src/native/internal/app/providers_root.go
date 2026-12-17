package app

import (
	"context"
	"sync"

	"github.com/pablopunk/nvm/native/internal/search"
)

// rootInput holds state shared by the root's providers for one query.
type rootInput struct {
	// updatePrompt is whether the root shows an update prompt, which replaces the Check for Updates row, as in 1.x.
	updatePrompt bool
	// loadBindings shares one background lookup between the providers that need shortcuts or aliases.
	loadBindings func() rootBindings
}

type rootBindings struct {
	shortcuts map[string]string
	aliases   map[string][]string
}

func (in *rootInput) bindings() rootBindings {
	if in.loadBindings == nil {
		return rootBindings{}
	}
	return in.loadBindings()
}

// captureRoot records the state needed on the UI thread and defers loading bindings to the providers.
func (p *App) captureRoot() *rootInput {
	accelerators := p.shortcutsManager().AcceleratorLoader()
	aliases := p.aliasStore()
	return &rootInput{
		updatePrompt: rootShowsUpdate(p.updateSnapshot().State),
		loadBindings: sync.OnceValue(func() rootBindings {
			return rootBindings{shortcuts: accelerators(), aliases: aliases.All()}
		}),
	}
}

// rootProviders builds the root's providers over a fresh capture of the state. The palette calls it on the UI
// thread at the start of every query.
func (p *App) rootProviders() []search.Provider {
	in := p.captureRoot()
	out := make([]search.Provider, 0, len(rootSources))
	for _, source := range rootSources {
		if source.provider != nil {
			out = append(out, source.provider(p, in))
			continue
		}
		rows := source.rows
		out = append(out, search.NewRowsProvider(source.id, func(_ context.Context, q string) []search.Item {
			return rows(p, in, q)
		}))
	}
	return out
}

// rootCommandProvider delegates per-built-in deadlines to the extension manager. A single coordinator deadline
// would discard the entire command catalog while several independently bounded built-ins are answering.
func rootCommandsProvider(p *App, in *rootInput) search.Provider {
	return rootCommandProvider{p: p, in: in}
}

type rootCommandProvider struct {
	p  *App
	in *rootInput
}

func (rootCommandProvider) ID() string       { return "commands" }
func (rootCommandProvider) OwnsCallBudgets() {}
func (r rootCommandProvider) Root(ctx context.Context) []search.Item {
	return commandRowsWithContext(ctx, r.p, r.in, "")
}
func (r rootCommandProvider) Search(ctx context.Context, q string, emit func(search.Batch)) {
	rows := commandRowsWithContext(ctx, r.p, r.in, q)
	if ctx.Err() == nil {
		emit(search.Batch{Items: rows, Final: true})
	}
}
