package chat

import (
	"strings"
	"testing"
)

// TestUserContentNamesAttachedFilesByPath checks the model reads the paths of attached files after the typed text, and
// a message of files alone is asked about them.
func TestUserContentNamesAttachedFilesByPath(t *testing.T) {
	typed := string(userContent(Message{Author: AuthorUser, Text: "summarize", Files: []File{NewFile("/home/u/report.pdf")}}, true))
	if !strings.Contains(typed, "summarize") || !strings.Contains(typed, "/home/u/report.pdf") {
		t.Fatalf("content = %s, want the text and the file path", typed)
	}
	alone := string(userContent(Message{Author: AuthorUser, Files: []File{NewFile("/home/u/a.txt"), NewFile("/home/u/b.txt")}}, true))
	if !strings.Contains(alone, "Look at the attached files.") || !strings.Contains(alone, "/home/u/b.txt") {
		t.Fatalf("content = %s, want the files prompt and both paths", alone)
	}
	if turns := textTurnsOf(Message{Author: AuthorUser, Files: []File{NewFile("/x")}, Status: StatusComplete}, false); len(turns) != 1 {
		t.Fatalf("turns = %d, want a message of files alone sent", len(turns))
	}
}

// TestAddFilesSkipsRepeatsAndStopsAtTheLimit checks a path attaches once and the limit names itself.
func TestAddFilesSkipsRepeatsAndStopsAtTheLimit(t *testing.T) {
	files, problem := AddFiles(nil, []File{NewFile("/a"), NewFile("/a")})
	if len(files) != 1 || problem != "" {
		t.Fatalf("files %v, problem %q; want one file", files, problem)
	}
	var many []File
	for i := range FileLimit + 1 {
		many = append(many, NewFile("/f"+string(rune('a'+i))))
	}
	files, problem = AddFiles(nil, many)
	if len(files) != FileLimit || problem != FileLimitCopy {
		t.Fatalf("%d files, problem %q; want the limit", len(files), problem)
	}
}
