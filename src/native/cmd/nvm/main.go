// Command nvm runs Nevermind as a native MyGo app. It only wires the app entry point. The same binary also
// serves as an extension child process when the host starts it with the child flag, reads one image for OCR, holds the on-device speech model for dictation, and runs
// the public "run <action-id>" command line.
package main

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/pablopunk/nvm/native/internal/app"
	"github.com/pablopunk/nvm/native/internal/ext/child"
	"github.com/pablopunk/nvm/native/internal/platform/onnxocr"
	"github.com/pablopunk/nvm/native/internal/platform/transcribecpp"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

// buildFlagsArgument prints the release link flags and exits, for the packaging checks in scripts/packaging.
const buildFlagsArgument = "--build-flags"

func main() {
	if code, handled := child.Main(os.Args); handled {
		os.Exit(code)
	}
	if code, handled := onnxocr.Main(os.Args, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
	if code, handled := transcribecpp.Main(os.Args, os.Stdin, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
	if actioncli.IsCommand(os.Args[1:]) {
		os.Exit(app.RunActionCommand(os.Args[1:]))
	}
	if len(os.Args) == 2 && os.Args[1] == buildFlagsArgument {
		fmt.Println(app.BuildFlags())
		return
	}
	keepTheLauncherHeapSmall()
	app.Run()
}

// launcherMemoryLimit is the heap the launcher, which stays resident all day, tries to stay under. Past it the
// collector runs sooner and hands freed pages back to the system, so a burst of decoded pictures does not leave the
// footprint at its peak for hours. It is a soft limit: live data above it is kept.
const launcherMemoryLimit = 512 << 20

// keepTheLauncherHeapSmall applies launcherMemoryLimit unless GOMEMLIMIT already sets one.
func keepTheLauncherHeapSmall() {
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(launcherMemoryLimit)
	}
}
