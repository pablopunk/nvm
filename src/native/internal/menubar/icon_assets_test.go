package menubar

import (
	"archive/zip"
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestExtensionGlyphPairs(t *testing.T) {
	icons, err := iconFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range icons.File {
		if entry.Method != zip.Store {
			t.Fatalf("%s needs decompression", entry.Name)
		}
		if strings.HasSuffix(entry.Name, "-white@2x.png") {
			continue
		}
		name := strings.TrimSuffix(entry.Name, "@2x.png")
		for _, dark := range []bool{false, true} {
			icon := ChooseGlyph(name, testLinux, dark)
			if _, err := png.DecodeConfig(bytes.NewReader(icon.PNG)); err != nil {
				t.Fatalf("%s: %v", icon.Asset, err)
			}
		}
	}
	if len(iconAsset("unknown-glyph@2x.png")) != 0 {
		t.Fatal("unknown glyph unexpectedly has an image")
	}
}
