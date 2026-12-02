package real

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/platform"
)

var lsappinfoName = regexp.MustCompile(`(?:"LSDisplayName"|\bname)\s*=\s*"([^"]+)"`)

// macSelectionSources names the frontmost app through Launch Services and its focused accessibility element through
// the helper. The palette is a nonactivating panel, so the app it was summoned over stays in front while it is shown.
type macSelectionSources struct {
	helper platform.Helper
	binary string
	ownPID int
}

// Identify names the app in front: on macOS the palette captures no window of its own.
func (m macSelectionSources) Identify(ctx context.Context, _ platform.FocusTarget) (platform.SelectionSource, error) {
	return m.Current(ctx)
}

// Current names the app in front and its focused control. Without the Accessibility permission the control is "".
func (m macSelectionSources) Current(ctx context.Context) (platform.SelectionSource, error) {
	asn, err := runLsappinfo(ctx, m.helper, "front")
	if err != nil || asn == "" {
		return platform.SelectionSource{}, platform.ErrNotFound
	}
	info, err := runLsappinfo(ctx, m.helper, "info", "-only", "bundleID", "-only", "pid", "-only", "name", asn)
	if err != nil {
		return platform.SelectionSource{}, err
	}
	app, found := parseLsappinfoApp(info)
	if !found {
		return platform.SelectionSource{}, platform.ErrNotFound
	}
	if app.PID == m.ownPID {
		return platform.SelectionSource{}, fmt.Errorf("the app in front is Nevermind: %w", platform.ErrConflict)
	}
	source := platform.SelectionSource{AppID: app.BundleID, PID: app.PID, Control: m.focusedControl(ctx, app.PID)}
	if match := lsappinfoName.FindStringSubmatch(info); match != nil {
		source.AppName = match[1]
	}
	return source, nil
}

// focusedControl is an opaque identity of the focused element of pid: a digest of its role, identifiers and frame, as
// the helper describes them. Any failure leaves it "", so the app is the narrowest target.
func (m macSelectionSources) focusedControl(ctx context.Context, pid int) string {
	callCtx, cancel := context.WithTimeout(ctx, macosCallTimeout)
	defer cancel()
	result, err := m.helper.Run(callCtx, m.binary, []string{"focused", strconv.Itoa(pid)}, nil)
	if err != nil || result.ExitCode != 0 || len(result.Stdout) == 0 {
		return ""
	}
	return controlDigest(result.Stdout)
}

// controlDigest keeps a control description out of logs and memory as plain words.
func controlDigest(description []byte) string {
	sum := sha256.Sum256(description)
	return hex.EncodeToString(sum[:12])
}

// macAccessibleReplace replaces the selection of the app in front through Accessibility. The helper reports success
// only once the element's value reflects the replacement.
func macAccessibleReplace(ctx context.Context, helper platform.Helper, binary, text string) (bool, error) {
	pid, err := macSelectionTarget(ctx, helper)
	if err != nil {
		return false, err
	}
	callCtx, cancel := context.WithTimeout(ctx, macosCallTimeout)
	defer cancel()
	result, err := helper.Run(callCtx, binary, []string{"replace", strconv.Itoa(pid)}, []byte(text))
	if err != nil {
		return false, err
	}
	switch result.ExitCode {
	case 0:
		return true, nil
	case helperExitNoSelection:
		return false, nil
	case helperExitDenied:
		return false, fmt.Errorf("selected text replace refused (Accessibility permission?): %w", platform.ErrDenied)
	case helperExitNotFrontmost:
		return false, fmt.Errorf("the source app lost focus: %w", platform.ErrConflict)
	}
	return false, fmt.Errorf("selected-text replace failed with status %d", result.ExitCode)
}
