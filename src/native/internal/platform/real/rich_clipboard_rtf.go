//go:build !windows

package real

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// The clipboard offers RTF writes where MyGo maps the RTF MIME type to the system's own RTF type: macOS resolves it to
// public.rtf and Linux offers it as is. Windows registers it under that literal name, which no Windows app reads, so the
// Windows clipboard does not offer RTF writes and callers put the plain text there.
var _ platform.RTFClipboard = (*clipboard)(nil)

// WriteRTF replaces the clipboard with plain text and RTF markup in one write.
func (c *clipboard) WriteRTF(text, rtf string) error {
	return mygo.Clipboard.Write(transfer.New(transfer.NewItem(
		transfer.Bytes(rtfFormat, []byte(rtf)),
		transfer.Bytes(transfer.Text, []byte(text)),
	)))
}
