package platform

import "slices"

// Capability names an intent the current system may or may not fulfill. Features ask Supported before
// showing a row; the names describe the outcome, not the mechanism.
type Capability string

// Every capability the ports can report. Add a constant here when a port gains an intent that some OS
// lacks, and document the OS behavior on the port.
const (
	CapabilityClipboardImage   Capability = "clipboard.image"
	CapabilityClipboardChanged Capability = "clipboard.changed"
	CapabilityClipboardPaste   Capability = "clipboard.paste"
	CapabilityShellReveal      Capability = "shell.reveal"
	CapabilityShellQuickLook   Capability = "shell.quickLook"
	CapabilityShellTrash       Capability = "shell.trash"
	CapabilityShellApps        Capability = "shell.installedApps"
	CapabilityShellAppIcons    Capability = "shell.appIcons"
	CapabilityShellBeep        Capability = "shell.beep"
	CapabilityScreensDisplays  Capability = "screens.displays"
	CapabilityNotifications    Capability = "notifications.show"
	CapabilityKeychain         Capability = "keychain.store"
	CapabilityProcessList      Capability = "processes.list"
	CapabilityProcessSignal    Capability = "processes.signal"
	CapabilityHelperRun        Capability = "helper.run"
	CapabilityGlobalHotkeys    Capability = "hotkeys.global"
	CapabilityTrayMenu         Capability = "tray.menu"
	CapabilityAutostart        Capability = "autostart.signIn"
	CapabilityFileWatch        Capability = "files.watch"
	CapabilitySystemLock       Capability = "system.lock"
	CapabilitySystemSleep      Capability = "system.sleep"
	CapabilitySystemRestart    Capability = "system.restart"
	CapabilitySystemShutDown   Capability = "system.shutDown"
	CapabilitySystemLogOut     Capability = "system.logOut"
	CapabilitySystemEmptyTrash Capability = "system.emptyTrash"
	CapabilitySystemSettings   Capability = "system.settings"
	CapabilityWindowPlacement  Capability = "window.placement"
	CapabilityWindowManagement Capability = "windows.manage"
	// The extension window capabilities, named as the extension API reports them.
	CapabilityWindowAlwaysOnTop     Capability = "windows.always-on-top"
	CapabilityWindowAllSpaces       Capability = "windows.all-spaces"
	CapabilityWindowFrameRestore    Capability = "windows.frame-restore"
	CapabilityWindowDisplayRecovery Capability = "windows.display-recovery"
	CapabilityFocusReturn           Capability = "focus.return"
	CapabilityFrontmostApp          Capability = "apps.frontmost"
	// CapabilityAppLifecycle reports apps as they start and quit, from system events rather than a poll.
	CapabilityAppLifecycle  Capability = "apps.lifecycle"
	CapabilityMicrophone    Capability = "microphone.capture"
	CapabilityTextRecognize Capability = "text.recognize"
	CapabilityScreenCapture Capability = "screen.capture"
	// CapabilityScreenWindowCapture captures one recorded window alone, never the palette, for its text to be read.
	CapabilityScreenWindowCapture Capability = "screen.window-capture"
	CapabilitySelectionCopy       Capability = "selection.copy"
	// CapabilitySelectionGuardedRead reads the selection of one approved app and window, with a positive check that
	// the focused field is not a password field before any copy. The built-in AI reads the selection only with it.
	CapabilitySelectionGuardedRead Capability = "selection.guarded-read"
	// CapabilitySelectionPrimary reads the text selected anywhere, as the display server's primary selection, with no
	// keystroke and no clipboard change (Linux with wl-paste, xclip or xsel).
	CapabilitySelectionPrimary Capability = "selection.primary"
	CapabilityWebView              Capability = "webview.embedded"
	CapabilityCameraPreview        Capability = "camera.preview"
	CapabilityCameraDevices        Capability = "camera.devices"
	CapabilityKeyboardTypeText     Capability = "keyboard.type-text"
	CapabilityAppRunning           Capability = "apps.running"
	CapabilityAppQuit              Capability = "apps.quit"
	// CapabilityAppForceQuit is ending an app's running instances at once, where the system ties each process to its
	// app positively (macOS today). Elsewhere force quit is unavailable rather than guessed.
	CapabilityAppForceQuit Capability = "apps.force-quit"
	CapabilityAppHide      Capability = "apps.hide"
	CapabilityAppUninstall Capability = "apps.uninstall"
	// CapabilityKeyPressApartFromRepeat tells a key pressed anew from the auto-repeat of a key held down, even one held
	// before the window took focus, so a held shortcut can never answer a question asked after it went down.
	CapabilityKeyPressApartFromRepeat Capability = "keyboard.press-apart-from-repeat"
)

// AllCapabilities lists every capability, sorted by name.
func AllCapabilities() []Capability {
	list := []Capability{
		CapabilityAutostart, CapabilityClipboardChanged, CapabilityClipboardImage, CapabilityClipboardPaste,
		CapabilityFileWatch, CapabilityFocusReturn, CapabilityFrontmostApp, CapabilityGlobalHotkeys, CapabilityHelperRun,
		CapabilityKeychain, CapabilityMicrophone, CapabilityNotifications, CapabilityProcessList,
		CapabilityProcessSignal, CapabilityScreensDisplays, CapabilityShellAppIcons, CapabilityShellApps,
		CapabilityShellBeep, CapabilityShellQuickLook, CapabilityShellReveal, CapabilityShellTrash, CapabilitySelectionCopy, CapabilitySelectionGuardedRead, CapabilitySelectionPrimary, CapabilitySystemEmptyTrash,
		CapabilitySystemLock, CapabilitySystemLogOut, CapabilitySystemRestart, CapabilitySystemSettings,
		CapabilitySystemShutDown, CapabilitySystemSleep, CapabilityTrayMenu, CapabilityWindowManagement,
		CapabilityWindowPlacement, CapabilityTextRecognize, CapabilityScreenCapture, CapabilityScreenWindowCapture,
		CapabilityWebView, CapabilityCameraPreview, CapabilityCameraDevices, CapabilityKeyboardTypeText, CapabilityKeyPressApartFromRepeat, CapabilityAppRunning, CapabilityAppQuit, CapabilityAppHide,
		CapabilityAppLifecycle,
		CapabilityAppForceQuit, CapabilityAppUninstall, CapabilityWindowAlwaysOnTop, CapabilityWindowAllSpaces, CapabilityWindowFrameRestore,
		CapabilityWindowDisplayRecovery,
	}
	slices.Sort(list)
	return list
}

// Capabilities is the set of capabilities one system supports. The zero value supports nothing.
type Capabilities struct {
	supported map[Capability]bool
}

// NewCapabilities returns the set that supports exactly the listed capabilities.
func NewCapabilities(list ...Capability) Capabilities {
	set := Capabilities{supported: make(map[Capability]bool, len(list))}
	for _, name := range list {
		set.supported[name] = true
	}
	return set
}

// Supported reports whether the system supports the capability. Unknown names are not supported.
func (c Capabilities) Supported(name Capability) bool {
	return c.supported[name]
}

// List returns the supported capabilities, sorted by name.
func (c Capabilities) List() []Capability {
	list := make([]Capability, 0, len(c.supported))
	for name, ok := range c.supported {
		if ok {
			list = append(list, name)
		}
	}
	slices.Sort(list)
	return list
}
