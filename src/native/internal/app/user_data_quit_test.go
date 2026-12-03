package app

import (
	"slices"
	"testing"
)

type recordingCloser struct{ order *[]string }

func (c recordingCloser) Close() error {
	*c.order = append(*c.order, "store")
	return nil
}

// The jobs' last saves must reach an open store, so quitting stops the jobs first and closes the store after.
func TestQuitStopsTheJobsBeforeItClosesTheUserStore(t *testing.T) {
	var order []string
	p := &App{stopJobs: func() { order = append(order, "jobs") }}
	p.closeUserStoreAfterJobs(recordingCloser{order: &order})
	if !slices.Equal(order, []string{"jobs", "store"}) {
		t.Fatalf("quit order = %v, want the jobs before the store", order)
	}
}
