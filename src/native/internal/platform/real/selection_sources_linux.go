package real

import (
	"context"
	"regexp"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// x11SelectionSources names the source window with xdotool and its app with xprop's WM_CLASS. X11 has no focused-control
// identity, so the window is the narrowest target.
type x11SelectionSources struct {
	helper platform.Helper
}

func newSelectionSources(helper platform.Helper) platform.SelectionSources {
	return x11SelectionSources{helper: helper}
}

// Identify names the app of the window the palette captured. Without a captured window (Wayland, or no focus port)
// nothing can be named.
func (s x11SelectionSources) Identify(ctx context.Context, captured platform.FocusTarget) (platform.SelectionSource, error) {
	if captured.Window == "" {
		return platform.SelectionSource{}, platform.ErrUnsupported
	}
	return s.sourceOfWindow(ctx, captured), nil
}

// Current names the window that has the keyboard now.
func (s x11SelectionSources) Current(ctx context.Context) (platform.SelectionSource, error) {
	active, err := focusX11{}.Active()
	if err != nil {
		return platform.SelectionSource{}, err
	}
	return s.sourceOfWindow(ctx, active), nil
}

// x11SourceOfWindow adds the window's class to its identity. A window without WM_CLASS keeps an empty app identity.
func (s x11SelectionSources) sourceOfWindow(ctx context.Context, window platform.FocusTarget) platform.SelectionSource {
	instance, class := parseWMClass(s.windowClassLine(ctx, window.Window))
	return platform.SelectionSource{AppName: class, AppID: instance, PID: window.PID, Window: window.Window}
}

// windowClassLine is xprop's WM_CLASS line for window, or "" when xprop fails.
func (s x11SelectionSources) windowClassLine(ctx context.Context, window string) string {
	ctx, cancel := context.WithTimeout(ctx, xdotoolTimeout)
	defer cancel()
	result, err := s.helper.Run(ctx, "xprop", []string{"-id", window, "WM_CLASS"}, nil)
	if err != nil || result.ExitCode != 0 {
		return ""
	}
	return string(result.Stdout)
}

var wmClassValues = regexp.MustCompile(`"([^"]*)"\s*,\s*"([^"]*)"`)

// parseWMClass reads the instance and class names of an xprop WM_CLASS line: WM_CLASS(STRING) = "mousepad", "Mousepad".
func parseWMClass(line string) (instance, class string) {
	match := wmClassValues.FindStringSubmatch(line)
	if match == nil {
		return "", ""
	}
	return match[1], match[2]
}

// accessibleReplace reports that Linux has no accessibility write; the paste gesture is the only way.
func accessibleReplace(context.Context, platform.Helper, string) (bool, error) {
	return false, platform.ErrUnsupported
}
