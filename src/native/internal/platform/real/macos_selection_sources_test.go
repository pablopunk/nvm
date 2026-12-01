package real

import (
	"context"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const testMacHelper = "/Applications/Nevermind.app/Contents/Resources/macos-helper"

func scriptFrontApp(helper *fake.Helper, pid string) {
	helper.Script(lsappinfoPath,
		fake.HelperScript{Stdout: []byte("ASN:0x0-0x1d01d:\n")},
		fake.HelperScript{Stdout: []byte("\"CFBundleIdentifier\"=\"com.apple.TextEdit\"\n\"pid\"=" + pid + "\n\"LSDisplayName\"=\"TextEdit\"\n")})
}

func TestMacSourceNamesTheFrontAppAndAnOpaqueControl(t *testing.T) {
	helper := fake.NewHelper()
	scriptFrontApp(helper, "412")
	helper.Script(testMacHelper, fake.HelperScript{Stdout: []byte("AXTextArea\t\tbody\t\t10,20,300,200")})
	sources := macSelectionSources{helper: helper, binary: testMacHelper, ownPID: 1}

	source, err := sources.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if source.AppName != "TextEdit" || source.AppID != "com.apple.TextEdit" || source.PID != 412 || !source.ControlKnown() {
		t.Fatalf("source = %+v", source)
	}
	if source.Control == "AXTextArea" || len(source.Control) != 24 {
		t.Fatalf("control %q is not an opaque digest", source.Control)
	}
	calls := helper.Calls()
	if last := calls[len(calls)-1]; last.Args[0] != "focused" || last.Args[1] != "412" {
		t.Fatalf("the helper was asked %v", last.Args)
	}
}

func TestMacSourceWithoutAccessibilityKeepsTheAppOnly(t *testing.T) {
	helper := fake.NewHelper()
	scriptFrontApp(helper, "412")
	helper.Script(testMacHelper, fake.HelperScript{ExitCode: helperExitDenied})
	source, err := macSelectionSources{helper: helper, binary: testMacHelper, ownPID: 1}.Current(context.Background())
	if err != nil || source.ControlKnown() || source.PID != 412 {
		t.Fatalf("source = %+v, %v; want the app without a control", source, err)
	}
}

func TestMacSourceIsNeverNevermindItself(t *testing.T) {
	helper := fake.NewHelper()
	scriptFrontApp(helper, "77")
	_, err := macSelectionSources{helper: helper, binary: testMacHelper, ownPID: 77}.Current(context.Background())
	if !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("err = %v; want ErrConflict", err)
	}
}

func TestMacAccessibleReplaceSendsTheTextAndReadsTheVerifiedResult(t *testing.T) {
	for _, tc := range []struct {
		exit     int
		replaced bool
		err      error
	}{{0, true, nil}, {helperExitNoSelection, false, nil}, {helperExitDenied, false, platform.ErrDenied}} {
		helper := fake.NewHelper()
		helper.Script(lsappinfoPath,
			fake.HelperScript{Stdout: []byte("ASN:0x0-0x1d01d:\n")},
			fake.HelperScript{Stdout: []byte("\"CFBundleIdentifier\"=\"com.apple.TextEdit\"\n\"pid\"=412\n")})
		helper.Script(testMacHelper, fake.HelperScript{ExitCode: tc.exit})
		replaced, err := macAccessibleReplace(context.Background(), helper, testMacHelper, "This is fine.")
		if replaced != tc.replaced || (tc.err == nil) != (err == nil) || (tc.err != nil && !errors.Is(err, tc.err)) {
			t.Fatalf("exit %d: replaced=%v err=%v", tc.exit, replaced, err)
		}
		calls := helper.Calls()
		if last := calls[len(calls)-1]; last.Args[0] != "replace" || string(last.Stdin) != "This is fine." {
			t.Fatalf("the helper got %v with %q", last.Args, last.Stdin)
		}
	}
}
