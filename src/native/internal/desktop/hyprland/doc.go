// Package hyprland is the desktop adapter for Hyprland, Omarchy included. It keeps Nevermind's shortcuts and window
// appearance in one module of the user's Hyprland config (see hyprconfig), caches what detection found so the palette
// never waits on it, remembers whether Hyprland runs the shortcuts, and wraps the hotkey port so an accelerator
// Hyprland runs is not also registered through the portal, which would run it twice.
//
// Layer: shortcuts.
package hyprland
