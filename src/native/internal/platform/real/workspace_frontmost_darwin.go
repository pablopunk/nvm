//go:build darwin

package real

import (
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// appKitPath is loaded once so NSWorkspace is registered even before the UI toolkit has loaded AppKit itself.
const appKitPath = "/System/Library/Frameworks/AppKit.framework/AppKit"

// workspaceSelectors are the Objective-C messages that name the frontmost application.
type workspaceSelectors struct {
	workspace            objc.Class
	pool                 objc.Class
	newObject            objc.SEL
	drain                objc.SEL
	sharedWorkspace      objc.SEL
	frontmostApplication objc.SEL
	processIdentifier    objc.SEL
	bundleIdentifier     objc.SEL
	localizedName        objc.SEL
	utf8String           objc.SEL
}

var loadWorkspaceSelectors = sync.OnceValues(func() (workspaceSelectors, bool) {
	if _, err := purego.Dlopen(appKitPath, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
		return workspaceSelectors{}, false
	}
	selectors := workspaceSelectors{
		workspace:            objc.GetClass("NSWorkspace"),
		pool:                 objc.GetClass("NSAutoreleasePool"),
		newObject:            objc.RegisterName("new"),
		drain:                objc.RegisterName("drain"),
		sharedWorkspace:      objc.RegisterName("sharedWorkspace"),
		frontmostApplication: objc.RegisterName("frontmostApplication"),
		processIdentifier:    objc.RegisterName("processIdentifier"),
		bundleIdentifier:     objc.RegisterName("bundleIdentifier"),
		localizedName:        objc.RegisterName("localizedName"),
		utf8String:           objc.RegisterName("UTF8String"),
	}
	return selectors, selectors.workspace != 0 && selectors.pool != 0
})

// workspaceFrontmostApp asks NSWorkspace in process for the application in front: a few Objective-C messages, no
// subprocess. It reports unavailable only when AppKit cannot be loaded.
func workspaceFrontmostApp() (app platform.WindowApp, found, available bool) {
	selectors, available := loadWorkspaceSelectors()
	if !available {
		return platform.WindowApp{}, false, false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(selectors.pool).Send(selectors.newObject)
	defer pool.Send(selectors.drain)
	front := objc.ID(selectors.workspace).Send(selectors.sharedWorkspace).Send(selectors.frontmostApplication)
	if front == 0 {
		return platform.WindowApp{}, false, true
	}
	pid := int(objc.Send[int32](front, selectors.processIdentifier))
	app, found = launchedApp(pid, nsString(front.Send(selectors.bundleIdentifier), selectors))
	if found {
		app.Name = nsString(front.Send(selectors.localizedName), selectors)
	}
	return app, found, true
}

// nsString is the Go string of an NSString, empty for nil.
func nsString(value objc.ID, selectors workspaceSelectors) string {
	if value == 0 {
		return ""
	}
	return objc.Send[string](value, selectors.utf8String)
}
