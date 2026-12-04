package supervisor

import (
	"slices"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// TestAChildThatFindsChangedFilesMakesTheHostScanAgain: the child is told the scanned revision, and its refusal of a
// changed folder asks the host for a new scan; any other load failure does not.
func TestAChildThatFindsChangedFilesMakesTheHostScanAgain(t *testing.T) {
	rescans := make(chan struct{}, 2)
	r := NewForRevision(Config{OnSourceChanged: func() { rescans <- struct{}{} }}, api.Identity{ID: "acme.scanned"}, "/x/main.go", "rev-1", nil)
	if !slices.Contains(r.childArgs(), protocol.RevisionArgPrefix+"rev-1") {
		t.Fatalf("args = %v; want the scanned revision", r.childArgs())
	}
	r.noteSourceChanged(&api.Failure{Message: "syntax error"})
	r.noteSourceChanged(&api.Failure{Message: protocol.SourceChangedMessage})
	select {
	case <-rescans:
	case <-time.After(5 * time.Second):
		t.Fatal("the host was not asked to scan again")
	}
	select {
	case <-rescans:
		t.Fatal("a plain load failure asked for a scan")
	case <-time.After(100 * time.Millisecond):
	}
	if slices.ContainsFunc(New(Config{}, api.Identity{}, "/x/main.go", nil).childArgs(), func(arg string) bool {
		return protocol.RevisionOf([]string{arg}) != ""
	}) {
		t.Fatal("a runtime with no revision named one")
	}
}
