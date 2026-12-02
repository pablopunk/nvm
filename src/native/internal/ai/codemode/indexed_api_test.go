package codemode

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/features/clipboard"
)

// The index shows an indexed service's api as the gate lets a program use it: no method the gate refuses and no field
// a list strips.
func TestTheIndexShowsOnlyTheClipboardAPIAProgramCanUse(t *testing.T) {
	index := indexOf(t, "Clipboard")
	contains(t, index, "API:\nctx.Clipboard() ClipboardHistory", "- List(query ClipboardQuery) ([]ClipboardEntry, error)", "- Copy(id string)",
		"- Remove(ids []string)", "### ClipboardQuery", "text:string", "limit:int", "types:[]string", "id:string", "filePaths:[]string", "createdAtMs:int64")
	for _, refused := range []string{"- Get(", "- Clear(", "html:string", "imagePath:", "imageDataUrl:", "thumbnailUrl:", "videoUrl:"} {
		if strings.Contains(index, refused) {
			t.Errorf("the index shows %q, which a program cannot use", refused)
		}
	}
}

// What the index says a listed item carries is what a list hands a program, for every kind of item.
func TestAListedItemCarriesOnlyTheFieldsTheIndexShows(t *testing.T) {
	g := newGate(gateConfig{rules: programRules()})
	now := time.Now()
	for _, entry := range []clipboard.Entry{
		{ID: "t", Kind: clipboard.KindText, Text: "x", CreatedAt: now},
		{ID: "h", Kind: clipboard.KindHTML, Text: "x", Original: "<b>x</b>", CreatedAt: now},
		{ID: "r", Kind: clipboard.KindRTF, Text: "x", Original: `{\rtf1 x}`, CreatedAt: now},
		{ID: "f", Kind: clipboard.KindFiles, Text: "/a", Paths: []string{"/a"}, CreatedAt: now},
		{ID: "i", Kind: clipboard.KindImage, ImageRef: "i.png", Width: 1, Height: 1, CreatedAt: now},
	} {
		data, _ := json.Marshal(g.handledClipboardEntry(entry))
		var fields map[string]any
		_ = json.Unmarshal(data, &fields)
		for field := range fields {
			if !slices.Contains(clipboardEntryFieldsAProgramReads, field) {
				t.Errorf("a listed %s item carries %q, which the index does not show", entry.Kind, field)
			}
		}
	}
}
