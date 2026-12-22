// Package session picks the desktop adapter for the running session. It is the one place that lists them.
//
// Layer: shortcuts.
package session

import (
	"github.com/pablopunk/nvm/native/internal/desktop"
	"github.com/pablopunk/nvm/native/internal/desktop/hyprland"
)

// adapters each return the integration of their desktop, or false when the session is another one.
var adapters = []func(desktop.Host) (desktop.Integration, bool){
	hyprland.Detect,
}

// Current is the integration for the running session, from the environment alone.
func Current(host desktop.Host) desktop.Integration {
	for _, detect := range adapters {
		if integration, ok := detect(host); ok {
			return integration
		}
	}
	return desktop.None{}
}
