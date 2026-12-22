//go:build darwin

package real

import (
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const serviceManagementPath = "/System/Library/Frameworks/ServiceManagement.framework/ServiceManagement"

// loginItemEnabled is SMAppServiceStatusEnabled.
const loginItemEnabled = 1

// loginItemSelectors are the Objective-C messages that read the app's login item.
type loginItemSelectors struct {
	service        objc.Class
	pool           objc.Class
	newObject      objc.SEL
	drain          objc.SEL
	mainAppService objc.SEL
	status         objc.SEL
}

var loadLoginItemSelectors = sync.OnceValues(func() (loginItemSelectors, bool) {
	if _, err := purego.Dlopen(serviceManagementPath, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
		return loginItemSelectors{}, false
	}
	selectors := loginItemSelectors{
		service:        objc.GetClass("SMAppService"),
		pool:           objc.GetClass("NSAutoreleasePool"),
		newObject:      objc.RegisterName("new"),
		drain:          objc.RegisterName("drain"),
		mainAppService: objc.RegisterName("mainAppService"),
		status:         objc.RegisterName("status"),
	}
	return selectors, selectors.service != 0 && selectors.pool != 0
})

// opensAtLogin asks the system's login item service on the calling thread. The service is another process that can take
// hundreds of milliseconds to answer, and MyGo's own reading always waits for it on the main thread.
func opensAtLogin() bool {
	selectors, available := loadLoginItemSelectors()
	if !available {
		return false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(selectors.pool).Send(selectors.newObject)
	defer pool.Send(selectors.drain)
	service := objc.ID(selectors.service).Send(selectors.mainAppService)
	return service != 0 && objc.Send[int64](service, selectors.status) == loginItemEnabled
}
