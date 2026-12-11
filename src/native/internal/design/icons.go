package design

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"log"
	"sync"

	"github.com/egoist/mygo/ui"
)

// lucideAll is every Lucide icon (ISC), written by scripts/lucide/generate.mjs, so the palette draws any Lucide name an
// extension uses, beyond the drawings the palette tunes itself.
//
//go:embed lucide_all.json.gz
var lucideAll []byte

// allIcons reads the embedded icons once, the first time a name the palette's own set lacks is drawn.
var allIcons = sync.OnceValue(func() map[string]string {
	icons := map[string]string{}
	reader, err := gzip.NewReader(bytes.NewReader(lucideAll))
	if err == nil {
		var data []byte
		if data, err = io.ReadAll(reader); err == nil {
			err = json.Unmarshal(data, &icons)
		}
	}
	if err != nil {
		log.Println("design: the Lucide icons did not load:", err)
	}
	return icons
})

// iconSource is the drawing of the icon called name: the palette's own, else Lucide's.
func iconSource(name string) (string, bool) {
	if src, ok := iconSources[name]; ok {
		return src, true
	}
	src, ok := allIcons()[name]
	return src, ok
}

// FirstIcon is the first of names the palette draws, such as a row's own icon then its extension's, or the puzzle
// piece when it draws none of them.
func FirstIcon(names ...string) string {
	for _, name := range names {
		if name != "" && HasIcon(name) {
			return name
		}
	}
	return "puzzle"
}

// HasIcon reports whether the palette draws an icon called name, rather than the puzzle piece of an unknown name.
func HasIcon(name string) bool {
	_, ok := iconSource(name)
	return ok
}

var (
	iconCache = map[string]*ui.SVG{}
	iconMu    sync.Mutex
)

// Icon returns the Lucide icon called name, parsed once and tinted by the caller's color. An unknown name
// draws the puzzle piece, so a typo shows up on screen rather than as a blank.
func Icon(name string) *ui.SVG {
	iconMu.Lock()
	defer iconMu.Unlock()
	if s, ok := iconCache[name]; ok {
		return s
	}
	src, ok := iconSource(name)
	if !ok {
		src = iconSources["puzzle"]
	}
	s := ui.MustParseSVG([]byte(src))
	iconCache[name] = s
	return s
}
