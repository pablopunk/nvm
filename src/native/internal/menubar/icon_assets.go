package menubar

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"io/fs"
	"sync"
)

// The archive stores both original 1.x PNG variants verbatim. Keep the directory
// lazy so the main tray icon and startup never need to open the extension catalog.
//
//go:embed icons.zip
var iconArchive []byte

var iconFiles = sync.OnceValues(func() (*zip.Reader, error) {
	return zip.NewReader(bytes.NewReader(iconArchive), int64(len(iconArchive)))
})

func iconAsset(name string) []byte {
	icons, err := iconFiles()
	if err != nil {
		return nil
	}
	data, err := fs.ReadFile(icons, name)
	if err != nil {
		return nil
	}
	return data
}
