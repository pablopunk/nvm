//go:build darwin

package real

import (
	"runtime"
	"sync"

	"github.com/ebitengine/purego/objc"
)

// pasteboardSelectors are the Objective-C messages that read the general pasteboard's change counter.
type pasteboardSelectors struct {
	pasteboard        objc.Class
	pool              objc.Class
	newObject         objc.SEL
	drain             objc.SEL
	generalPasteboard objc.SEL
	changeCount       objc.SEL
}

var loadPasteboardSelectors = sync.OnceValues(func() (pasteboardSelectors, bool) {
	if _, ok := loadWorkspaceSelectors(); !ok {
		return pasteboardSelectors{}, false
	}
	selectors := pasteboardSelectors{
		pasteboard:        objc.GetClass("NSPasteboard"),
		pool:              objc.GetClass("NSAutoreleasePool"),
		newObject:         objc.RegisterName("new"),
		drain:             objc.RegisterName("drain"),
		generalPasteboard: objc.RegisterName("generalPasteboard"),
		changeCount:       objc.RegisterName("changeCount"),
	}
	return selectors, selectors.pasteboard != 0 && selectors.pool != 0
})

// pasteboardChangeCount is NSPasteboard.general.changeCount, which every write by any process moves forward.
func pasteboardChangeCount() (uint64, bool) {
	selectors, available := loadPasteboardSelectors()
	if !available {
		return 0, false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(selectors.pool).Send(selectors.newObject)
	defer pool.Send(selectors.drain)
	general := objc.ID(selectors.pasteboard).Send(selectors.generalPasteboard)
	if general == 0 {
		return 0, false
	}
	return uint64(objc.Send[int64](general, selectors.changeCount)), true
}
