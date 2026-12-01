package clipboard

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func clipboardToolCall(name, args string) api.AIToolCall {
	return api.AIToolCall{Name: name, Args: json.RawMessage(args)}
}

// The history may hold secrets, so the host asks before the AI reads it, whatever a tool declares.
func TestClipboardToolsNeverRunUnasked(t *testing.T) {
	manifest := New(nil).Manifest()
	if err := manifest.ValidateBuiltIn(); err != nil {
		t.Fatal(err)
	}
	for _, tool := range manifest.AITools {
		if class := manifest.EnforcedAIToolClass(tool); class == api.AIToolRead || class == api.AIToolWrite {
			t.Errorf("%s runs as %s", tool.Name, class)
		}
	}
}

// A copy puts history on the clipboard, where any app can read it, so the user is asked every time.
func TestCopyingAClipboardItemAsksEveryTime(t *testing.T) {
	manifest := New(nil).Manifest()
	found := false
	for _, tool := range manifest.AITools {
		if tool.Name != toolCopy {
			continue
		}
		found = true
		if class := manifest.EnforcedAIToolClass(tool); class != api.AIToolExternal {
			t.Fatalf("%s runs as %s; want external", tool.Name, class)
		}
	}
	if !found {
		t.Fatalf("the clipboard built-in gives no %s tool", toolCopy)
	}
}

func TestSearchClipboardReturnsMatchingTextNewestFirst(t *testing.T) {
	ctx := newFakeContext(text("a", "meeting notes for monday", 1), text("b", "grocery list", 2), text("c", "monday standup", 3))
	result, err := New(nil).CallAITool(ctx, clipboardToolCall(toolSearch, `{"query":"monday"}`))
	entries, _ := result.([]toolEntry)
	if err != nil || len(entries) != 2 || entries[0].ID != "a" || entries[1].Text != "monday standup" {
		t.Fatalf("entries = %+v, %v", entries, err)
	}
}

// A delete is described with the items' first lines from the history, so the question names what goes.
func TestDeletingClipboardItemsIsDescribedFromTheHistory(t *testing.T) {
	ctx := newFakeContext(text("a", "secret token\nsecond line", 1), text("b", "grocery list", 2))
	described, err := New(nil).DescribeAITool(ctx, clipboardToolCall(toolDelete, `{"ids":["a","b"]}`))
	if err != nil || described != "Delete 2 items from clipboard history: “secret token second line”, “grocery list”" {
		t.Fatalf("described = %q, %v", described, err)
	}
	if _, err := New(nil).CallAITool(ctx, clipboardToolCall(toolDelete, `{"ids":["a"]}`)); err != nil || len(ctx.history.removed) != 1 {
		t.Fatalf("err = %v, removed %v", err, ctx.history.removed)
	}
}

func TestAClipboardToolRefusesAnItemTheHistoryNoLongerHas(t *testing.T) {
	ctx := newFakeContext(text("a", "kept", 1))
	_, err := New(nil).DescribeAITool(ctx, clipboardToolCall(toolDelete, `{"ids":["gone"]}`))
	if !errors.Is(err, api.ErrInvalidInput) || !strings.Contains(err.Error(), "search first") {
		t.Fatalf("err = %v", err)
	}
}

func TestCopyClipboardItemPutsItBackOnTheClipboard(t *testing.T) {
	ctx := newFakeContext(text("a", "hello", 1))
	if _, err := New(nil).CallAITool(ctx, clipboardToolCall(toolCopy, `{"id":"a"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := New(nil).CallAITool(ctx, clipboardToolCall(toolCopy, `{"id":"gone"}`)); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("copying a missing item: err = %v", err)
	}
}

// A copy's question shows the whole item it puts on the clipboard: every line of its text, its HTML and every file path,
// never the shortened title the list shows.
func TestACopysQuestionShowsTheWholeItem(t *testing.T) {
	long := "first line\nsecond line\n" + strings.Repeat("secret ", 40) + "\nlast line"
	ctx := newFakeContext(
		text("t", long, 1),
		api.ClipboardEntry{ID: "h", Type: kindHTML, Text: "bold\nnext", HTML: "<b>bold</b><br>next"},
		api.ClipboardEntry{ID: "f", Type: kindFiles, FilePath: "/a/one.txt", FilePaths: []string{"/a/one.txt", "/b/two.txt", "/c/three.txt"}},
	)
	for id, want := range map[string][]string{
		"t": {long},
		"h": {"bold\nnext", "<b>bold</b><br>next"},
		"f": {"/a/one.txt", "/b/two.txt", "/c/three.txt"},
	} {
		described, err := New(nil).DescribeAITool(ctx, clipboardToolCall(toolCopy, `{"id":"`+id+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range want {
			if !strings.Contains(described, part) {
				t.Fatalf("the question for %s is %q; it misses %q", id, described, part)
			}
		}
	}
}
