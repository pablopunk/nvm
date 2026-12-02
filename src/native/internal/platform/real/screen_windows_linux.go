//go:build linux

package real

import (
	"context"
	"errors"
	"image"
	"os"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/x11"
)

// newScreenWindows is nil unless one X11 window can be named and captured here (see screenWindowCaptureCapable).
func newScreenWindows(helper platform.Helper) platform.ScreenWindows {
	if !screenWindowCaptureCapable("linux", os.Getenv, programInstalled) {
		return nil
	}
	return x11ScreenWindows{x: x11Windows{helper: helper}, ownPID: os.Getpid()}
}

// x11ScreenWindows names the window the palette took the keyboard from and captures it by window ID. Nevermind's own
// visible windows are painted out of the picture wherever they lie over it, since an X server without a compositor
// hands back whatever is drawn on top.
type x11ScreenWindows struct {
	x      x11Windows
	ownPID int
}

// Identify reads the window hint names, which must still belong to the app in front and not to Nevermind.
func (s x11ScreenWindows) Identify(ctx context.Context, hint platform.ScreenWindowHint) (platform.ScreenWindow, error) {
	if hint.App.PID == 0 || hint.App.PID == s.ownPID {
		return platform.ScreenWindow{}, platform.ErrConflict
	}
	id, err := s.windowOf(ctx, hint)
	if err != nil {
		return platform.ScreenWindow{}, err
	}
	window, ok := s.x.readWindow(ctx, id)
	if !ok {
		return platform.ScreenWindow{}, platform.ErrNotFound
	}
	if window.PID != hint.App.PID {
		return platform.ScreenWindow{}, platform.ErrConflict
	}
	return platform.ScreenWindow{AppName: window.Class, AppID: window.Class, PID: window.PID, Key: windowKey(window.PID, window.ID), Title: window.Title}, nil
}

// windowOf is the window hint names, or the app's top window when the palette took the keyboard from none.
func (s x11ScreenWindows) windowOf(ctx context.Context, hint platform.ScreenWindowHint) (uint32, error) {
	if hint.Window != "" {
		id, err := strconv.ParseUint(hint.Window, 10, 32)
		if err != nil {
			return 0, platform.ErrNotFound
		}
		return uint32(id), nil
	}
	record, err := s.x.FocusedWindow(ctx, hint.App.PID)
	if err != nil {
		return 0, platform.ErrNotFound
	}
	id, ok := windowIDOf(record.Key)
	if !ok {
		return 0, platform.ErrNotFound
	}
	return id, nil
}

// CaptureWindow saves the window's client area once the window still exists and the same process owns it, then
// paints Nevermind's own windows out of it.
func (s x11ScreenWindows) CaptureWindow(ctx context.Context, window platform.ScreenWindow, dst string) error {
	if window.PID == s.ownPID {
		return platform.ErrConflict
	}
	id, ok := windowIDOf(window.Key)
	if !ok || window.Key != windowKey(window.PID, id) {
		return platform.ErrTargetGone
	}
	current, ok := s.x.readWindow(ctx, id)
	if !ok || current.PID != window.PID {
		return platform.ErrTargetGone
	}
	client, ok := s.x.readGeometry(ctx, id)
	if !ok {
		return platform.ErrTargetGone
	}
	if _, err := s.x.call(ctx, x11ImportBinary, "-window", windowIDArg(id), dst); err != nil {
		return errors.Join(errScreenWindowCapture, err)
	}
	own, err := s.ownWindowsOver(ctx, client)
	if err != nil {
		return err
	}
	return paintOutRegions(dst, own)
}

// errScreenWindowCapture is a capture tool that failed for a reason it did not name.
var errScreenWindowCapture = errors.New("the window capture failed")

// errOwnWindowsUnknown refuses a capture when Nevermind's own windows could not be listed, so none can be painted out.
var errOwnWindowsUnknown = errors.New("could not list Nevermind's own windows to keep them out of the capture")

// ownWindowsOver lists, in the picture's coordinates, the parts of Nevermind's visible windows that lie over client.
func (s x11ScreenWindows) ownWindowsOver(ctx context.Context, client x11.Rect) ([]image.Rectangle, error) {
	ids, err := s.ownVisibleWindows(ctx)
	if err != nil {
		return nil, err
	}
	var regions []image.Rectangle
	for _, id := range ids {
		own, ok := s.x.readGeometry(ctx, id)
		if !ok {
			return nil, errOwnWindowsUnknown
		}
		if overlap, ok := own.Intersect(client); ok {
			regions = append(regions, image.Rect(overlap.X-client.X, overlap.Y-client.Y, overlap.X-client.X+overlap.Width, overlap.Y-client.Y+overlap.Height))
		}
	}
	return regions, nil
}

// ownVisibleWindows lists Nevermind's mapped windows. xdotool exits 1 with no output when no window matches, which
// means none is shown; any other failure leaves the list unknown.
func (s x11ScreenWindows) ownVisibleWindows(ctx context.Context) ([]uint32, error) {
	callCtx, cancel := context.WithTimeout(ctx, x11CallTimeout)
	defer cancel()
	result, err := s.x.helper.Run(callCtx, xdotoolBinary, []string{"search", "--onlyvisible", "--pid", strconv.Itoa(s.ownPID)}, nil)
	if err != nil {
		return nil, errors.Join(errOwnWindowsUnknown, err)
	}
	output := strings.TrimSpace(string(result.Stdout))
	if result.ExitCode == 1 && output == "" {
		return nil, nil
	}
	if result.ExitCode != 0 {
		return nil, errOwnWindowsUnknown
	}
	var ids []uint32
	for _, field := range strings.Fields(output) {
		id, err := strconv.ParseUint(field, 10, 32)
		if err != nil {
			return nil, errOwnWindowsUnknown
		}
		ids = append(ids, uint32(id))
	}
	return ids, nil
}
