//go:build !darwin

package real

import "github.com/egoist/mygo"

// opensAtLogin reads the autostart entry, a local file or registry value.
func opensAtLogin() bool { return mygo.App.OpenAtLogin() }
