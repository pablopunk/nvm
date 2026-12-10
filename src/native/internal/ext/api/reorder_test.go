package api

import (
	"path/filepath"
	"testing"
)

func TestOnlyAPlainListCanBeReordered(t *testing.T) {
	reorder := &ActionRef{ID: "reorder"}
	ok := View{Kind: ViewList, Title: "Rows", Items: []Item{{ID: "a"}}, OnReorder: reorder}
	if err := ok.Validate(); err != nil {
		t.Fatalf("plain list: %v", err)
	}
	for name, view := range map[string]View{
		"grid":     {Kind: ViewGrid, Title: "Rows", Grid: &GridSpec{}, OnReorder: reorder},
		"sections": {Kind: ViewList, Title: "Rows", Sections: []ItemSection{{Title: "S"}}, OnReorder: reorder},
		"search":   {Kind: ViewList, Title: "Rows", Search: &ActionRef{ID: "s"}, OnReorder: reorder},
		"drag out": {Kind: ViewList, Title: "Rows", Items: []Item{{ID: "a", File: &FileRef{Path: filepath.Join(t.TempDir(), "a")}}}, OnReorder: reorder},
	} {
		if err := view.Validate(); err == nil {
			t.Fatalf("%s: a reorderable view was accepted", name)
		}
	}
}
