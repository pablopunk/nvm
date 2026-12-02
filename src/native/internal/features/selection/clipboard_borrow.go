package selection

import (
	"context"
	"slices"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// clipboardBorrow is one guarded borrow of the clipboard, kept by its change counter. last is the latest change the
// borrow made or took as its own; attributed is false once the clipboard changed in a way the borrow cannot
// attribute, and then nothing is ever written back.
type clipboardBorrow struct {
	ports      guardedPorts
	clip       platform.Clipboard
	clock      platform.Clock
	snapshot   platform.ClipboardSnapshot
	last       uint64
	attributed bool
	owned      []uint64
}

// writeMarker puts marker on the clipboard and records its change. The marker's change is the borrow's only when the
// marker is still there and the counter did not move while that was checked.
func (b *clipboardBorrow) writeMarker(marker string) error {
	lease, err := b.ports.clip.WriteTemporaryText(marker)
	if err != nil {
		return err
	}
	count, err := b.ports.counter.ChangeCount()
	if err != nil {
		return err
	}
	owned, err := b.ports.clip.StillOwns(lease)
	if err != nil {
		return err
	}
	if again, err := b.ports.counter.ChangeCount(); err != nil || !owned || again != count {
		return orClipboardChanged(err)
	}
	b.take(count)
	return nil
}

// awaitCopy polls the counter for the copy's change. None in time means nothing was selected; exactly one more is the
// copy's; more than one is a change the borrow cannot attribute.
func (b *clipboardBorrow) awaitCopy(ctx context.Context) (string, error) {
	for attempt := 1; ; attempt++ {
		count, err := b.ports.counter.ChangeCount()
		if err != nil {
			return "", err
		}
		switch {
		case count == b.last+1:
			return b.takeCopy(count)
		case count != b.last:
			b.attributed = false
			return "", ErrClipboardChanged
		case attempt >= pollAttempts:
			return "", nil
		}
		if err := waitPoll(ctx, b.clock); err != nil {
			return "", err
		}
	}
}

// takeCopy reads the copy's change and takes it as the borrow's own. Formats and text come from that one change: a
// counter that moved while they were read is refused.
func (b *clipboardBorrow) takeCopy(count uint64) (string, error) {
	formats, err := b.clip.Formats()
	if err != nil {
		return "", err
	}
	text, err := b.clip.ReadText()
	if err != nil {
		return "", err
	}
	if again, err := b.ports.counter.ChangeCount(); err != nil || again != count {
		b.attributed = false
		return "", orClipboardChanged(err)
	}
	b.take(count)
	return copiedText(formats, text)
}

// copiedText is the text a copy put on the clipboard. A copy of nothing is no selection; a concealed copy or one with
// no text, such as an image alone, is refused.
func copiedText(formats []platform.ClipboardFormat, text string) (string, error) {
	switch {
	case slices.Contains(formats, platform.FormatConcealed):
		return "", ErrProtectedField
	case text != "":
		return text, nil
	case len(formats) == 0:
		return "", nil
	}
	return "", ErrCopiedNoText
}

// take records count as the borrow's latest own change.
func (b *clipboardBorrow) take(count uint64) {
	b.last, b.attributed = count, true
	b.owned = append(b.owned, count)
}

// restore writes the snapshot back while the clipboard still shows the borrow's latest own change, and never after a
// change the borrow cannot attribute.
func (b *clipboardBorrow) restore() error {
	if !b.attributed {
		return nil
	}
	after, restored, err := b.ports.counter.RestoreIfChangeCount(b.snapshot, b.last)
	if restored {
		b.owned = append(b.owned, after)
	}
	return err
}

// orClipboardChanged is err, or ErrClipboardChanged when the clipboard changed without an error.
func orClipboardChanged(err error) error {
	if err != nil {
		return err
	}
	return ErrClipboardChanged
}
