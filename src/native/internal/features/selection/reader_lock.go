package selection

import "context"

// readerLock is the one lock of the clipboard every read, replace and paste takes. A guarded read waits for it only
// while its context lasts.
type readerLock chan struct{}

func newReaderLock() readerLock { return make(readerLock, 1) }

// Lock waits for the lock.
func (l readerLock) Lock() { l <- struct{}{} }

// Unlock releases the lock.
func (l readerLock) Unlock() { <-l }

// LockUntil waits for the lock, or returns ctx's error once ctx ends.
func (l readerLock) LockUntil(ctx context.Context) error {
	select {
	case l <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
