package hyprland

import (
	"maps"
	"slices"

	"github.com/pablopunk/nvm/native/internal/desktop"
	"github.com/pablopunk/nvm/native/internal/desktop/hyprland/hyprconfig"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

// moduleFor is the module for the user's shortcuts: the palette key toggles the palette, and every other bound action
// runs through the action command line, so a key also starts Nevermind when it is not running. The app's windows (matched
// by their app ID only) carry no compositor border, and its panels (matched by their layer namespace) blur what is
// behind their translucent glass.
func moduleFor(desired desktop.Desired) hyprconfig.Desired {
	palette, actions, id := desired.Palette, desired.Actions, desired.Identity
	var d hyprconfig.Desired
	if palette != "" {
		d.Binds = append(d.Binds, bindFor(palette, shortcuts.PaletteToggleID, id.Executable))
	}
	for _, actionID := range slices.Sorted(maps.Keys(actions)) {
		if accelerator := actions[actionID]; accelerator != "" && actionID != shortcuts.PaletteID {
			d.Binds = append(d.Binds, bindFor(accelerator, actionID, id.Executable))
		}
	}
	d.Appearance = hyprconfig.Appearance{Undecorated: true, Classes: id.Classes, Glass: true, Namespaces: id.Namespaces}
	return d
}

func bindFor(accelerator, actionID, executable string) hyprconfig.Bind {
	return hyprconfig.Bind{
		Accelerator: shortcuts.Normalize(accelerator),
		// exec runs the command through sh -c in both config formats.
		Command: actioncli.Invocation(executable, actionID, "linux"),
	}
}
