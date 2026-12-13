package real

import (
	"context"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// maxPrimarySelectionBytes bounds the text one read keeps, so a huge selection cannot fill memory.
const maxPrimarySelectionBytes = 1 << 20

// primaryCommand is the program that prints the primary selection and the arguments that make it do so.
type primaryCommand struct {
	binary string
	args   []string
}

// primarySelectionCommand picks the program that reads the primary selection of this session: wl-paste in a Wayland
// session, xclip or xsel under X11 (an X11 display also exists under XWayland, where they see the same selection).
func primarySelectionCommand(goos string, getenv func(string) string, hasTool func(string) bool) (primaryCommand, bool) {
	if goos != "linux" {
		return primaryCommand{}, false
	}
	if isWaylandSession(goos, getenv) && hasTool("wl-paste") {
		return primaryCommand{binary: "wl-paste", args: []string{"--primary", "--no-newline"}}, true
	}
	if getenv("DISPLAY") == "" {
		return primaryCommand{}, false
	}
	switch {
	case hasTool("xclip"):
		return primaryCommand{binary: "xclip", args: []string{"-o", "-selection", "primary"}}, true
	case hasTool("xsel"):
		return primaryCommand{binary: "xsel", args: []string{"-o", "-p"}}, true
	}
	return primaryCommand{}, false
}

// primarySelection is the production PrimarySelection port.
type primarySelection struct {
	helper  platform.Helper
	command primaryCommand
	found   bool
}

// NewPrimarySelection returns the port for this session: it reports ErrUnsupported where no tool reads the primary
// selection.
func NewPrimarySelection(helper platform.Helper, getenv func(string) string, hasTool func(string) bool) platform.PrimarySelection {
	command, found := primarySelectionCommand(runtime.GOOS, getenv, hasTool)
	return primarySelection{helper: helper, command: command, found: found}
}

// ReadPrimarySelection prints the primary selection. The tools exit non-zero when nothing is selected, which is an empty
// selection, not a failure.
func (p primarySelection) ReadPrimarySelection(ctx context.Context) (string, error) {
	if !p.found {
		return "", platform.ErrUnsupported
	}
	result, err := p.helper.Run(ctx, p.command.binary, p.command.args, nil)
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 || len(result.Stdout) == 0 {
		return "", nil
	}
	return clipSelection(string(result.Stdout)), nil
}

// clipSelection keeps the first maxPrimarySelectionBytes of text on a character boundary and trims the line the tool
// may add.
func clipSelection(text string) string {
	if len(text) > maxPrimarySelectionBytes {
		text = text[:maxPrimarySelectionBytes]
		for len(text) > 0 && !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	return strings.TrimRight(text, "\x00")
}
