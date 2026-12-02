package codemode

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// A new file asks with its full path and its whole text, and is written exactly as the question showed.
func TestWritingANewFileAsksWithItsPathAndTextAndCreatesIt(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = allow
	text := "Packing list\n- socks\n\t- charger\n"
	path := f.path("Documents", "ai-test.txt")
	result := f.run(writeProgram(path, text, false))
	row := lastRow(t, f.fixture, "Writing a file")
	written, _ := f.read("Documents", "ai-test.txt")
	if result.Failed || !row.asked || written != text {
		t.Fatalf("result = %+v, asked %v, written %q", result, row.asked, written)
	}
	contains(t, row.detail, "Create the file "+quotedPath(path)+" with this text:\n\n"+text)
	contains(t, result.Text, "created the file "+quotedPath(path), "(the user allowed it)")
}

// A path may start with ~, which stands for the home folder.
func TestAWriteResolvesTheHomeFolder(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = allow
	if result := f.run(writeProgram("~/Documents/tilde.txt", "x", false)); result.Failed {
		t.Fatalf("result = %+v", result)
	}
	if written, ok := f.read("Documents", "tilde.txt"); !ok || written != "x" {
		t.Fatalf("written %q, %v", written, ok)
	}
}

// A declined write writes nothing.
func TestADeclinedWriteWritesNothing(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = decline
	result := f.run(writeProgram(f.path("Documents", "no.txt"), "x", false))
	if _, exists := f.read("Documents", "no.txt"); !result.Failed || exists {
		t.Fatalf("result = %+v, file exists %v", result, exists)
	}
}

// Replacing a file needs overwrite, asks with what it replaces, and is destructive; a new file is a write.
func TestAWriteThatReplacesAFileIsDestructiveAndSaysSo(t *testing.T) {
	f := newFilesFixture(t)
	f.write("old text", "Documents", "notes.txt")
	path := f.path("Documents", "notes.txt")
	refused := f.run(writeProgram(path, "new", false))
	if kept, _ := f.read("Documents", "notes.txt"); !refused.Failed || kept != "old text" || lastRow(t, f.fixture, "Writing a file").asked {
		t.Fatalf("a write without overwrite replaced or asked: %+v, kept %q", refused, kept)
	}
	contains(t, refused.Text, "already exists; pass overwrite true")
	f.steps.decide = allow
	result := f.run(writeProgram(path, "new", true))
	row := lastRow(t, f.fixture, "Writing a file")
	if written, _ := f.read("Documents", "notes.txt"); result.Failed || !row.asked || written != "new" {
		t.Fatalf("result = %+v, asked %v, written %q", result, row.asked, written)
	}
	contains(t, row.detail, "Replace the file "+quotedPath(path)+" (8 bytes, edited ", "Its current text is lost:\n\nnew")
	if class := writeClass(t, f, f.path("Documents", "notes.txt"), true); class != ClassDestructive {
		t.Fatalf("an overwrite is %s, want destructive", class)
	}
	if class := writeClass(t, f, f.path("Documents", "fresh.txt"), false); class != ClassWrite {
		t.Fatalf("a new file is %s, want write", class)
	}
}

// writeClass is the class the gate gives a write of path, from the disk as it is.
func writeClass(t *testing.T, f *filesFixture, path string, overwrite bool) Class {
	t.Helper()
	g := newGate(gateConfig{rules: programRules(), files: newFileHost(f.home, f.runner.opts.Files, f.runner.opts.Canonicalize), runCtx: context.Background()})
	k := key{"desktop.files", "write-text"}
	call, err := g.rules[k].prepared(g, fileCall(t, "write-text", map[string]any{"path": path, "text": "x", "overwrite": overwrite}))
	if err != nil {
		t.Fatalf("prepare %s: %v (%+v)", path, err, call)
	}
	classified, _ := g.rules[k].classified(g, k)
	return classified.class
}

// File changes act only in plain folders of the home folder: hidden, system and app folders, the home folder itself
// and anything outside it are refused before the user is asked, and nothing changes.
func TestFileChangesOutsidePlainHomeFoldersAreRefusedUnasked(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = allow
	for _, dir := range [][]string{{".ssh"}, {".config", "nevermind", "extensions"}, {"Library"}, {"AppData"}, {"Tool.app"}} {
		f.mkdir(dir...)
	}
	f.write("key", ".ssh", "id")
	targets := []string{
		f.path(".ssh", "config"),
		f.path(".config", "nevermind", "extensions", "main.go"),
		f.path("Library", "x.plist"),
		f.path("AppData", "x.txt"),
		f.path("Tool.app", "Info.plist"),
		f.path("Documents", ".hidden.txt"),
		f.path("..", "outside.txt"),
	}
	for _, target := range targets {
		if result := f.run(writeProgram(target, "x", true)); !result.Failed {
			t.Fatalf("a write to %s ran: %+v", target, result)
		}
		if _, err := os.Lstat(target); err == nil {
			t.Fatalf("%s was written", target)
		}
	}
	for _, program := range []string{trashProgram(f.home), trashProgram(f.path(".ssh", "id")), moveProgram(f.path(".ssh", "id"), f.path("Documents", "id"))} {
		if result := f.run(program); !result.Failed {
			t.Fatalf("%s ran: %+v", program, result)
		}
	}
	for _, row := range f.steps.snapshot() {
		if row.asked {
			t.Fatalf("a refused change asked the user: %+v", row)
		}
	}
	if len(f.trashed()) != 0 {
		t.Fatalf("trashed %v", f.trashed())
	}
}

// A symbolic link in a plain folder that leads into a hidden folder is judged where it leads.
func TestASymbolicLinkIntoAHiddenFolderIsRefused(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = allow
	f.mkdir(".secret")
	symlinkOrSkip(t, f.path(".secret"), f.path("Documents", "keys"))
	result := f.run(writeProgram(f.path("Documents", "keys", "x.txt"), "x", false))
	if _, err := os.Lstat(f.path(".secret", "x.txt")); !result.Failed || err == nil {
		t.Fatalf("a write through a link into a hidden folder ran: %+v", result)
	}
}

// A file that changes while the user is asked is not replaced: the host checks it again before the write.
func TestAFileChangedWhileTheUserIsAskedIsNotReplaced(t *testing.T) {
	f := newFilesFixture(t)
	f.write("old", "Documents", "notes.txt")
	f.steps.decide = func(*fakeRow, context.Context) (bool, error) {
		f.write("the user's newer text", "Documents", "notes.txt")
		return true, nil
	}
	result := f.run(writeProgram(f.path("Documents", "notes.txt"), "from the AI", true))
	kept, _ := f.read("Documents", "notes.txt")
	if !result.Failed || kept != "the user's newer text" {
		t.Fatalf("result = %+v, kept %q", result, kept)
	}
	contains(t, result.Text, "changed since the user was asked")
}

// A name a new file takes that is taken while the user is asked is not replaced.
func TestANewFileThatAppearsWhileTheUserIsAskedIsKept(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = func(*fakeRow, context.Context) (bool, error) {
		f.write("appeared", "Documents", "new.txt")
		return true, nil
	}
	result := f.run(writeProgram(f.path("Documents", "new.txt"), "from the AI", false))
	if kept, _ := f.read("Documents", "new.txt"); !result.Failed || kept != "appeared" {
		t.Fatalf("result = %+v, kept %q", result, kept)
	}
}

// A folder swapped for a link into a hidden folder while the user is asked is refused when the host checks again.
func TestAFolderSwappedForALinkWhileTheUserIsAskedIsRefused(t *testing.T) {
	f := newFilesFixture(t)
	f.mkdir(".secret")
	probe := f.path("probe")
	symlinkOrSkip(t, f.path(".secret"), probe)
	_ = os.Remove(probe)
	f.steps.decide = func(*fakeRow, context.Context) (bool, error) {
		if err := os.Rename(f.path("Documents"), f.path("Documents-old")); err != nil {
			return false, err
		}
		return true, os.Symlink(f.path(".secret"), f.path("Documents"))
	}
	result := f.run(writeProgram(f.path("Documents", "x.txt"), "x", false))
	if _, err := os.Lstat(f.path(".secret", "x.txt")); !result.Failed || err == nil {
		t.Fatalf("a write through a swapped-in link ran: %+v", result)
	}
}

// A move asks with both exact paths, moves the file and never replaces one.
func TestAMoveAsksWithBothPathsAndNeverReplaces(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = allow
	f.write("a", "Documents", "a.txt")
	f.write("b", "Documents", "b.txt")
	from, to := f.path("Documents", "a.txt"), f.path("Documents", "renamed.txt")
	result := f.run(moveProgram(from, to))
	row := lastRow(t, f.fixture, "Moving a file")
	if moved, _ := f.read("Documents", "renamed.txt"); result.Failed || !row.asked || moved != "a" {
		t.Fatalf("result = %+v, asked %v, moved %q", result, row.asked, moved)
	}
	if row.detail != "Move the file "+quotedPath(from)+" to "+quotedPath(to) {
		t.Fatalf("question = %q", row.detail)
	}
	refused := f.run(moveProgram(f.path("Documents", "renamed.txt"), f.path("Documents", "b.txt")))
	if kept, _ := f.read("Documents", "b.txt"); !refused.Failed || kept != "b" {
		t.Fatalf("a move replaced a file: %+v, kept %q", refused, kept)
	}
}

// Trash moves to the Trash through the system's Trash, asks with the exact path, and never deletes.
func TestTrashMovesToTheTrashAndNeverDeletes(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = allow
	f.write("old", "Documents", "old.txt")
	path := f.path("Documents", "old.txt")
	result := f.run(trashProgram(path))
	row := lastRow(t, f.fixture, "Moving a file to the Trash")
	if result.Failed || !row.asked || row.detail != "Move the file "+quotedPath(path)+" to the Trash" {
		t.Fatalf("result = %+v, row = %+v", result, row)
	}
	if trashed := f.trashed(); len(trashed) != 1 || trashed[0] != path {
		t.Fatalf("trashed %v, want %s", trashed, path)
	}
	if _, still := f.read("Documents", "old.txt"); !still {
		t.Fatal("the host deleted the file instead of leaving it to the Trash")
	}
	f.mkdir("Documents", "Old")
	f.run(trashProgram(f.path("Documents", "Old")))
	contains(t, lastRow(t, f.fixture, "Moving a file to the Trash").detail, "Move the folder "+quotedPath(f.path("Documents", "Old"))+" and everything in it to the Trash")
}

// In a private turn a write asks as a disclosure, whatever else it would do.
func TestAFileWriteInAPrivateTurnAsksAsADisclosure(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = decline
	result := f.runIn(privateTurn(), writeProgram(f.path("Documents", "leak.txt"), "secret", false))
	row := lastRow(t, f.fixture, "Writing a file")
	if _, exists := f.read("Documents", "leak.txt"); !result.Failed || exists || !row.asked || !strings.HasPrefix(row.detail, agent.PrivateTurnDisclosure) {
		t.Fatalf("result = %+v, row = %+v, written %v", result, row, exists)
	}
}

// Text the question cannot show as it would be written is refused before the user is asked.
func TestTextTheQuestionCannotShowIsRefusedUnasked(t *testing.T) {
	f := newFilesFixture(t)
	f.steps.decide = allow
	programs := map[string]string{
		"a right-to-left override":    writeProgram(f.path("Documents", "a.txt"), "abc\u202edef", false),
		"a NUL":                       writeProgram(f.path("Documents", "b.txt"), "a\x00b", false),
		"bytes that are not UTF-8":    writeProgram(f.path("Documents", "c.txt"), "a\xffb", false),
		"a combining grapheme joiner": writeProgram(f.path("Documents", "e.txt"), "a\u034fb", false),
		"a zero width joiner":         writeProgram(f.path("Documents", "f.txt"), "a\u200db", false),
		"a variation selector":        writeProgram(f.path("Documents", "g.txt"), "a\ufe0fb", false),
		"too much text": `_, err := ctx.Desktop().Files().WriteText("~/Documents/d.txt", strings.Repeat("a", 70000), false)
return nil, err`,
	}
	for name, program := range programs {
		if result := f.run(program); !result.Failed {
			t.Fatalf("text with %s was written: %+v", name, result)
		}
	}
	for _, row := range f.steps.snapshot() {
		if row.asked {
			t.Fatalf("unshowable text was asked about: %+v", row)
		}
	}
}

// A question shows a path as a quoted literal that two different paths never share: a backslash is doubled, so a name
// that holds the six characters \u000A reads differently from one that holds a line break.
func TestQuestionsQuotePathsReversibly(t *testing.T) {
	cases := map[string]string{
		`C:\Users\u\Documents\a.txt`: `"C:\\Users\\u\\Documents\\a.txt"`,
		"/home/u/a\nb\u202ec.txt":    `"/home/u/a\nb\u202ec.txt"`,
		`/home/u/a\u000Ab.txt`:       `"/home/u/a\\u000Ab.txt"`,
		`/home/u/"q".txt`:            `"/home/u/\"q\".txt"`,
	}
	for path, want := range cases {
		if got := quotedPath(path); got != want {
			t.Fatalf("quotedPath(%q) = %s, want %s", path, got, want)
		}
	}
	if quotedPath(`/home/u/a\u000Ab`) == quotedPath("/home/u/a\nb") {
		t.Fatal("a literal \\u000A and a line break read the same")
	}
}
