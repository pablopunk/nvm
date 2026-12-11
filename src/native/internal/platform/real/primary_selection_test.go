package real

import (
	"context"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func hasOnly(names ...string) func(string) bool {
	return func(name string) bool {
		for _, n := range names {
			if n == name {
				return true
			}
		}
		return false
	}
}

func TestPrimarySelectionReadsWithTheToolOfTheSession(t *testing.T) {
	wayland := environment(map[string]string{"XDG_SESSION_TYPE": "wayland", "WAYLAND_DISPLAY": "wayland-1", "DISPLAY": ":0"})
	x11 := environment(map[string]string{"XDG_SESSION_TYPE": "x11", "DISPLAY": ":0"})
	cases := []struct {
		name, goos string
		env        func(string) string
		tools      []string
		binary     string
		found      bool
	}{
		{"hyprland", "linux", wayland, []string{"wl-paste", "xclip"}, "wl-paste", true},
		{"wayland without wl-paste falls to xwayland xclip", "linux", wayland, []string{"xclip"}, "xclip", true},
		{"x11 xclip", "linux", x11, []string{"xclip", "xsel"}, "xclip", true},
		{"x11 xsel", "linux", x11, []string{"xsel"}, "xsel", true},
		{"no tool", "linux", x11, nil, "", false},
		{"no display", "linux", environment(map[string]string{}), []string{"xclip"}, "", false},
		{"macos has the guarded read instead", "darwin", x11, []string{"xclip"}, "", false},
	}
	for _, c := range cases {
		command, found := primarySelectionCommand(c.goos, c.env, hasOnly(c.tools...))
		if found != c.found || command.binary != c.binary {
			t.Errorf("%s: got %q, %v; want %q, %v", c.name, command.binary, found, c.binary, c.found)
		}
	}
}

func TestThePrimarySelectionCapabilityFollowsTheTool(t *testing.T) {
	wayland := environment(map[string]string{"XDG_SESSION_TYPE": "wayland", "WAYLAND_DISPLAY": "wayland-1"})
	if !capabilitiesFor("linux", wayland, hasOnly("wl-paste")).Supported(platform.CapabilitySelectionPrimary) {
		t.Fatal("selection.primary is omitted on Wayland with wl-paste")
	}
	if capabilitiesFor("linux", wayland, hasOnly()).Supported(platform.CapabilitySelectionPrimary) {
		t.Fatal("selection.primary is offered without a tool")
	}
	if capabilitiesFor("darwin", wayland, hasOnly("wl-paste")).Supported(platform.CapabilitySelectionPrimary) {
		t.Fatal("selection.primary is offered on macOS")
	}
}

// scriptedHelper answers one helper run.
type scriptedHelper struct {
	result platform.HelperResult
	err    error
	ran    []string
}

func (h *scriptedHelper) Run(_ context.Context, binary string, args []string, _ []byte) (platform.HelperResult, error) {
	h.ran = append(h.ran, binary)
	return h.result, h.err
}

func TestPrimarySelectionReturnsTheTextAndTreatsANonZeroExitAsEmpty(t *testing.T) {
	port := primarySelection{helper: &scriptedHelper{result: platform.HelperResult{Stdout: []byte("hello")}}, found: true, command: primaryCommand{binary: "wl-paste"}}
	if text, err := port.ReadPrimarySelection(context.Background()); text != "hello" || err != nil {
		t.Fatalf("read = %q, %v; want hello", text, err)
	}
	port.helper = &scriptedHelper{result: platform.HelperResult{ExitCode: 1, Stdout: []byte("ignored")}}
	if text, err := port.ReadPrimarySelection(context.Background()); text != "" || err != nil {
		t.Fatalf("empty selection read = %q, %v; want nothing and no error", text, err)
	}
}

func TestPrimarySelectionWithoutAToolIsUnsupportedAndAToolFailureIsAnError(t *testing.T) {
	if _, err := (primarySelection{}).ReadPrimarySelection(context.Background()); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("err = %v; want ErrUnsupported", err)
	}
	boom := errors.New("boom")
	port := primarySelection{helper: &scriptedHelper{err: boom}, found: true}
	if _, err := port.ReadPrimarySelection(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("err = %v; want the helper's", err)
	}
}
