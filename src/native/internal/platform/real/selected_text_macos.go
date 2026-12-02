package real

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// The exit codes of the Swift helper's read and copy operations, the contract macos-selected-text.ts reads as well.
const (
	helperExitDenied        = 2
	helperExitNoSelection   = 3
	helperExitNotFrontmost  = 4
	helperExitModifiersHeld = 5
	helperExitProtected     = 6
	helperExitWindowChanged = 7
	helperExitUnverified    = 8
)

// macSelectionTarget is the pid of the app in front, the process both operations act on. Nevermind itself is never a
// target: the keyboard would be the palette's.
func macSelectionTarget(ctx context.Context, helper platform.Helper) (int, error) {
	app, found, err := frontmostApp(ctx, helper)
	if err != nil {
		return 0, err
	}
	if !found || app.PID == os.Getpid() {
		return 0, fmt.Errorf("no app other than Nevermind is in front: %w", platform.ErrConflict)
	}
	return app.PID, nil
}

// macSelectionCall runs one helper operation on the app in front and maps its exit code to a port error.
func macSelectionCall(ctx context.Context, helper platform.Helper, binary, operation string) ([]byte, error) {
	pid, err := macSelectionTarget(ctx, helper)
	if err != nil {
		return nil, err
	}
	return runSelectionHelper(ctx, helper, binary, operation, strconv.Itoa(pid))
}

// macGuardedSelectionCall runs one guarded helper operation on target. The helper itself checks, immediately before
// it acts, that target's app is in front with target's window focused, so the app in front is never looked up here.
func macGuardedSelectionCall(ctx context.Context, helper platform.Helper, binary, operation string, target platform.SelectionTarget) ([]byte, error) {
	if target.PID <= 0 || target.PID == os.Getpid() || target.Window == "" {
		return nil, fmt.Errorf("selected text %s has no approved app and window: %w", operation, platform.ErrUnverifiedTarget)
	}
	return runSelectionHelper(ctx, helper, binary, operation, strconv.Itoa(target.PID), target.Window)
}

// runSelectionHelper runs the helper with args and maps its exit code to a port error.
func runSelectionHelper(ctx context.Context, helper platform.Helper, binary, operation string, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, macosCallTimeout)
	defer cancel()
	result, err := helper.Run(callCtx, binary, append([]string{operation}, args...), nil)
	if err != nil {
		return nil, err
	}
	switch result.ExitCode {
	case 0:
		return result.Stdout, nil
	case helperExitNoSelection:
		return nil, nil
	case helperExitDenied:
		return nil, fmt.Errorf("selected text %s refused (Accessibility permission?): %w", operation, platform.ErrDenied)
	case helperExitNotFrontmost:
		return nil, fmt.Errorf("the source app lost focus: %w", platform.ErrConflict)
	case helperExitModifiersHeld:
		return nil, fmt.Errorf("the shortcut's modifier keys were still held: %w", platform.ErrConflict)
	case helperExitProtected:
		return nil, fmt.Errorf("selected text %s refused a password field: %w", operation, platform.ErrProtectedTarget)
	case helperExitWindowChanged:
		return nil, fmt.Errorf("the approved window is no longer focused: %w", platform.ErrConflict)
	case helperExitUnverified:
		return nil, fmt.Errorf("selected text %s could not check the focused field: %w", operation, platform.ErrUnverifiedTarget)
	}
	return nil, fmt.Errorf("selected-text %s failed with status %d", operation, result.ExitCode)
}

// macAccessibleSelection reads the selection of the app in front through Accessibility. "" means there was none to read.
func macAccessibleSelection(ctx context.Context, helper platform.Helper, binary string) (string, error) {
	out, err := macSelectionCall(ctx, helper, binary, "read")
	return string(out), err
}

// macCopySelection sends Command+C to the app in front through the helper. The helper waits for the shortcut's own
// modifier keys to be released and posts the copy with exactly the Command flag, so Command+Control+Alt+R held down
// never turns the copy into another shortcut.
func macCopySelection(ctx context.Context, helper platform.Helper, binary string) error {
	_, err := macSelectionCall(ctx, helper, binary, "copy")
	return err
}

// macGuardedAccessibleSelection reads target's selection through Accessibility after the helper checked that target's
// app and window are in front.
func macGuardedAccessibleSelection(ctx context.Context, helper platform.Helper, binary string, target platform.SelectionTarget) (string, error) {
	out, err := macGuardedSelectionCall(ctx, helper, binary, "read-guarded", target)
	return string(out), err
}

// macGuardedCopySelection sends Command+C to target after the helper checked that target's app and window are in
// front and that its focused element exists and is not a secure field.
func macGuardedCopySelection(ctx context.Context, helper platform.Helper, binary string, target platform.SelectionTarget) error {
	_, err := macGuardedSelectionCall(ctx, helper, binary, "copy-guarded", target)
	return err
}
