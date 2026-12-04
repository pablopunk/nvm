package app

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	appfeat "github.com/pablopunk/nvm/native/internal/features/apps"
)

// The chats register their tools before the app services start, so the programs' app lifecycle is read at each run:
// one the app starts after registration is the one a program reaches.
func TestProgramsReachTheAppServicesStartedAfterRegistration(t *testing.T) {
	p := &App{}
	var opts codemode.Options
	p.addProgramDesktop(&opts)
	if opts.Apps == nil {
		t.Fatal("programs get no app lifecycle")
	}
	if lifecycle := opts.Apps(); lifecycle != nil {
		t.Fatalf("before the app services start, programs reach %v", lifecycle)
	}
	started := &appfeat.Services{}
	p.appsvc = started
	if lifecycle, _ := opts.Apps().(*appfeat.Services); lifecycle != started {
		t.Fatalf("after the app services start, programs reach %v, want the started services", opts.Apps())
	}
}
