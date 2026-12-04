package real

import (
	"errors"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// shell uses the default applications and file manager through MyGo.
type shell struct{}

// OpenPath opens a file or folder with its default application.
func (shell) OpenPath(path string) error { return mygo.Shell.OpenPath(path) }

// OpenURL opens a web address in the default browser.
func (shell) OpenURL(url string) error { return mygo.Shell.OpenExternal(url) }

// Reveal selects an item in the file manager. MyGo reports no error for it.
func (shell) Reveal(path string) error {
	mygo.Shell.ShowItemInFolder(path)
	return nil
}

// QuickLook shows an item in the system quick preview. Only macOS has one; see quicklook_darwin.go.
func (shell) QuickLook(path string) error { return quickLook(path) }

// OpenWith opens a file with one application where the OS can choose it; see openwith_darwin.go.
func (shell) OpenWith(path string, app platform.App) error { return openWith(path, app) }

// Trash moves an item to the Trash. MyGo refuses to delete permanently when the OS has no Trash for it.
func (shell) Trash(path string) error { return mygo.Shell.TrashItem(path) }

var _ platform.GuardedTrash = shell{}

// errAppClosing is the refusal of a Trash asked for after the app's main thread stopped taking work.
var errAppClosing = errors.New("the app is closing, so nothing was moved to the Trash")

// TrashUnchanged checks the item and moves it to the Trash in one turn of the main thread, the thread MyGo dispatches
// the Trash on, so nothing the main thread runs can come between the check and the dispatch.
func (shell) TrashUnchanged(path string, unchanged func() error) error {
	var err error
	ran := false
	mygo.RunOnMain(func() {
		ran = true
		if err = unchanged(); err == nil {
			err = mygo.Shell.TrashItem(path)
		}
	})
	if !ran {
		return errAppClosing
	}
	return err
}

// InstalledApps lists the launchable applications, sorted by name.
func (shell) InstalledApps() ([]platform.App, error) {
	found, err := mygo.Shell.InstalledApps()
	if err != nil {
		return nil, err
	}
	apps := make([]platform.App, 0, len(found))
	for _, app := range found {
		apps = append(apps, platform.App{Name: app.Name, ID: app.ID, Path: app.Path})
	}
	return apps, nil
}

// AppIcon returns the file manager's icon as PNG.
func (shell) AppIcon(path string, size int) ([]byte, error) {
	return mygo.Shell.FileIcon(path, size)
}

// LaunchApp starts an application or brings it forward. On Linux a desktop entry starts in its own systemd scope where
// the user's systemd runs (see scopedAppLauncher), so Quit can tell its processes apart.
func (shell) LaunchApp(app platform.App) error {
	if handled, err := appScopes.launch(app); handled {
		return err
	}
	return mygo.Shell.LaunchApp(mygo.InstalledApp{Name: app.Name, ID: app.ID, Path: app.Path})
}

// Beep plays the system alert sound.
func (shell) Beep() { mygo.Shell.Beep() }
