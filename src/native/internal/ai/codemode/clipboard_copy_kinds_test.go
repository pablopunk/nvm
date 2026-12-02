package codemode

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/clipboard"
)

// copyNewest finds the newest item of the history and copies it back.
const copyNewest = `items, err := ctx.Clipboard().List(api.ClipboardQuery{})
if err != nil || len(items) == 0 { return "nothing found", err }
_, err = ctx.Clipboard().Copy(items[0].ID)
return nil, err`

// Formatted text is copied as its plain text only, and its question says so: no markup is written by the AI.
func TestFormattedTextIsCopiedAsPlainTextAndTheQuestionSaysSo(t *testing.T) {
	for _, entry := range []clipboard.Entry{
		{ID: clipboard.HTMLID("<b>bold</b> move"), Kind: clipboard.KindHTML, Text: "bold move", Original: "<b>bold</b> move"},
		{ID: clipboard.RTFID(`{\rtf1 \b bold\b0 move}`), Kind: clipboard.KindRTF, Text: "bold move", Original: `{\rtf1 \b bold\b0 move}`},
	} {
		t.Run(string(entry.Kind), func(t *testing.T) {
			f := newClipboardFixture(t)
			f.rememberEntry(entry)
			f.steps.decide = allow
			if result := f.run(copyNewest); result.Failed {
				t.Fatalf("result %+v", result)
			}
			html, _ := f.clipboard.ReadHTML()
			rtf, _ := f.clipboard.ReadRTF()
			if f.clipboardText() != "bold move" || html != "" || rtf != "" {
				t.Fatalf("the clipboard holds text %q, HTML %q, RTF %q; want the plain text alone", f.clipboardText(), html, rtf)
			}
			contains(t, lastRow(t, f.fixture, "Copying a clipboard item").detail, "Copy back to the clipboard as plain text, without its formatting: formatted text", "“bold move”")
		})
	}
}

func TestAPictureIsNotCopiedByTheAI(t *testing.T) {
	f := newClipboardFixture(t)
	f.rememberEntry(clipboard.Entry{ID: clipboard.ImageID("ab"), Kind: clipboard.KindImage, ImageRef: "ab.png", Hash: "ab", Width: 3, Height: 2, Bytes: 10})
	f.steps.decide = allow
	result := f.run(copyNewest)
	if !result.Failed {
		t.Fatalf("a picture was copied: %+v", result)
	}
	contains(t, result.Text, "the AI cannot copy a picture back to the clipboard; copy it from Clipboard History instead")
	if lastRow(t, f.fixture, "Copying a clipboard item").asked {
		t.Fatal("the user was asked about a copy the AI may not make")
	}
}

// The question shows the whole text it copies; text longer than a question can show is refused, unasked.
func TestTheCopyQuestionShowsTheWholeTextAndLongerTextIsRefused(t *testing.T) {
	f := newClipboardFixture(t)
	whole := strings.Repeat("a", maxAICopyRunes-1) + "Z"
	f.remember(whole)
	f.steps.decide = allow
	if result := f.run(copyNewest); result.Failed || f.clipboardText() != whole {
		t.Fatalf("result %+v; the clipboard holds %d characters", result, len(f.clipboardText()))
	}
	if detail := lastRow(t, f.fixture, "Copying a clipboard item").detail; !strings.Contains(detail, whole+"”") || strings.Contains(detail, "more characters") {
		t.Fatal("the copy question did not show the whole text")
	}
	f.remember(whole + "!")
	result := f.run(copyNewest)
	if !result.Failed {
		t.Fatalf("text past the bound was copied: %+v", result)
	}
	contains(t, result.Text, fmt.Sprintf("more than the %d the AI may copy back; copy it from Clipboard History instead", maxAICopyRunes))
	if lastRow(t, f.fixture, "Copying a clipboard item").asked {
		t.Fatal("the user was asked about text past the bound")
	}
}

// A file list is copied as files, and its question lists every path as the history stored it, without looking at a
// file; a longer list than the bound is refused.
func TestAFileListQuestionListsEveryPathAndALongerListIsRefused(t *testing.T) {
	f := newClipboardFixture(t)
	paths := make([]string, maxAICopyFiles)
	for i := range paths {
		paths[i] = absoluteTestPath(fmt.Sprintf("missing-%03d.txt", i))
	}
	f.rememberEntry(clipboard.Entry{ID: clipboard.FilesID(paths), Kind: clipboard.KindFiles, Text: strings.Join(paths, "\n"), Paths: paths})
	f.steps.decide = allow
	if result := f.run(copyNewest); result.Failed {
		t.Fatalf("result %+v", result)
	}
	if copied, _ := f.clipboard.ReadFilePaths(); len(copied) != maxAICopyFiles || copied[maxAICopyFiles-1] != paths[maxAICopyFiles-1] {
		t.Fatalf("the clipboard holds %d files", len(copied))
	}
	detail := lastRow(t, f.fixture, "Copying a clipboard item").detail
	contains(t, detail, fmt.Sprintf("%d files", maxAICopyFiles), strconv.Quote(paths[0]), strconv.Quote(paths[maxAICopyFiles-1]))
	if strings.Contains(detail, "missing)") || strings.Contains(detail, "more") {
		t.Fatalf("the file question looked at the files or left some out: %s", detail[:200])
	}
	longer := append(paths, absoluteTestPath("one-more.txt"))
	f.rememberEntry(clipboard.Entry{ID: clipboard.FilesID(longer), Kind: clipboard.KindFiles, Text: strings.Join(longer, "\n"), Paths: longer})
	result := f.run(copyNewest)
	if !result.Failed {
		t.Fatalf("a file list past the bound was copied: %+v", result)
	}
	contains(t, result.Text, fmt.Sprintf("lists %d files, more than the %d the AI may copy back", maxAICopyFiles+1, maxAICopyFiles))
}

// The list question shows the whole query the history runs: its words trimmed as the history trims them, its types and
// its limit.
func TestTheListQuestionShowsTheWholeEffectiveQuery(t *testing.T) {
	f := newClipboardFixture(t)
	f.steps.decide = allow
	words := "  " + strings.Repeat("long words ", 12) + "end  "
	f.run(`return ctx.Clipboard().List(api.ClipboardQuery{Text: "` + words + `", Types: []string{"text", "html", "text"}, Limit: 500})`)
	contains(t, lastRow(t, f.fixture, "Reading clipboard history").detail,
		fmt.Sprintf("Read up to %d clipboard history items matching “%s”, of types text, html only", maxClipboardItems, strings.TrimSpace(words)))
	f.run(`return ctx.Clipboard().List(api.ClipboardQuery{})`)
	contains(t, lastRow(t, f.fixture, "Reading clipboard history").detail, fmt.Sprintf("Read the %d newest clipboard history items", defaultClipboardItems))
	result := f.run(`return ctx.Clipboard().List(api.ClipboardQuery{Types: []string{"secrets"}})`)
	if !result.Failed {
		t.Fatalf("an unknown type was listed: %+v", result)
	}
	contains(t, result.Text, `"secrets" is not a clipboard type`)
}

// A file path that is not valid UTF-8 is refused before anyone is asked: the write would replace its bytes and could
// name another file. Paths that differ only by a trailing space read differently in the question.
func TestAFilePathThatIsNotValidTextIsRefusedAndPathsAreQuoted(t *testing.T) {
	f := newClipboardFixture(t)
	invalid := []string{absoluteTestPath("caf\xe9.txt")}
	f.rememberEntry(clipboard.Entry{ID: clipboard.FilesID(invalid), Kind: clipboard.KindFiles, Text: invalid[0], Paths: invalid})
	f.steps.decide = allow
	if result := f.run(copyNewest); !result.Failed || !strings.Contains(result.Text, "not valid text") {
		t.Fatalf("an invalid path was not refused: %+v", result)
	}
	if copied, _ := f.clipboard.ReadFilePaths(); len(copied) != 0 {
		t.Fatalf("the clipboard holds %q", copied)
	}
	spaced := []string{absoluteTestPath("a.txt"), absoluteTestPath("a.txt ")}
	f.rememberEntry(clipboard.Entry{ID: clipboard.FilesID(spaced), Kind: clipboard.KindFiles, Text: strings.Join(spaced, "\n"), Paths: spaced})
	if result := f.run(copyNewest); result.Failed {
		t.Fatalf("result %+v", result)
	}
	contains(t, lastRow(t, f.fixture, "Copying a clipboard item").detail, strconv.Quote(spaced[0]), strconv.Quote(spaced[1]))
}

// absoluteTestPath is an absolute path on any platform for a file that does not exist: the copy checks paths are
// absolute, and nothing looks at the file.
func absoluteTestPath(name string) string {
	return filepath.Join(filepath.VolumeName(os.TempDir())+string(filepath.Separator), "nowhere", name)
}
