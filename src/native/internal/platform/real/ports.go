// Package real implements the platform ports on the operating system: MyGo for the desktop intents
// (clipboard, shell, screens, notifications, secrets, tray, global shortcuts, login items) and the
// standard library for files, network, time, helper processes and per-OS process information.
//
// MyGo calls must run after the app has started (App.Run); the composition root builds these ports
// before that and the calls themselves fail loudly if made too early, as MyGo documents.
package real

import (
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// NewPorts returns the production port set. Call it once the app has started: its capabilities ask MyGo for the
// system web view, which loads WebKitGTK on Linux. Loaded before GTK, WebKitGTK brings libwayland-client in ahead of
// gtk4-layer-shell, and every panel then opens as an ordinary window that compositors frame.
func NewPorts() platform.Ports {
	env := processSystemEnvironment()
	commandPort := commands{userPath: newUserPathCache()}
	windows := newWindowManager(helper{})
	frontmostChanges, appLifecycle := newWorkspaceWatches(windows)
	return platform.Ports{
		OSRelease:        newOSRelease(),
		Clock:            realClock{},
		FS:               osFS{},
		HTTP:             newHTTPClient(),
		PublicHTTP:       newPublicHTTP(),
		LocalPrograms:    NewLocalPrograms(),
		ToolServerHTTP:   NewToolServerHTTP(),
		Resolver:         resolver{},
		Clipboard:        newClipboard(),
		Paster:           NewPaster(helper{}, nil),
		SelectedText:     NewSelectedText(helper{}),
		PrimarySelection: NewPrimarySelection(helper{}, os.Getenv, hasTool),
		Shell:            shell{},
		Screens:          screens{},
		Notifier:         notifier{},
		Keychain:         keychain{},
		DeepLinks:        deepLinks{},
		Processes:        processes{},
		AppProcesses:     newAppProcesses(helper{}),
		Helper:           helper{},
		Commands:         commandPort,
		Desktops:         NewDesktopSwitcher(env.goos, commandPort),
		Hotkeys:          hotkeys{},
		Focus:            newFocus(),
		Tray:             trayHost{},
		Autostart:        autostart{},
		System:           newSystem(helper{}, shell{}, env.goos, env.home, env.user),
		Permissions:      newPermissions(helper{}),
		Windows:          windows,
		FrontmostChanges: frontmostChanges,
		AppLifecycle:     appLifecycle,
		Capabilities:     Capabilities(),
		Microphone:       newMicrophone(),
		Opus:             opusCodec{},
		Speech:           speechRecognizer{},
		Downloads:        newFileDownloader(),
		Cameras:          newCameras(),
		FileDialog:       fileDialog{},
		Text:             newTextRecognizer(helper{}),
		FilePictures:     newFilePictures(helper{}),
		Capture:          newScreenCapturer(helper{}),
		ScreenWindows:    newScreenWindows(helper{}),
		OutputMute:       newOutputMute(helper{}),
		FileDrag:         fileDrag{},
		DirectoryAccess:  directoryAccess{},
		SystemShortcuts:  newSystemShortcuts(helper{}),
	}
}
