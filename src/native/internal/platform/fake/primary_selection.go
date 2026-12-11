package fake

import (
	"context"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// PrimarySelection answers reads with the text set by Select, and counts them.
type PrimarySelection struct {
	mu    sync.Mutex
	text  string
	err   error
	reads int
}

var _ platform.PrimarySelection = (*PrimarySelection)(nil)

// NewPrimarySelection returns a primary selection with nothing selected.
func NewPrimarySelection() *PrimarySelection { return &PrimarySelection{} }

// Select makes text the selection later reads return.
func (p *PrimarySelection) Select(text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.text = text
}

// Fail makes later reads return err.
func (p *PrimarySelection) Fail(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.err = err
}

// Reads is how many times the selection was read.
func (p *PrimarySelection) Reads() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reads
}

// ReadPrimarySelection returns the selected text, or the failure set with Fail.
func (p *PrimarySelection) ReadPrimarySelection(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reads++
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return p.text, p.err
}
