package real

import (
	"slices"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// trayMenuClicks keeps menu changes separate from showing the native menu.
// A menu action can replace the rows or close the tray during the popup.
type trayMenuClicks struct {
	mu        sync.Mutex
	show      func()
	primary   func()
	secondary func()
}

func (c *trayMenuClicks) setMenu(items []platform.MenuItem, popup func([]platform.MenuItem)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.show = nil
	if len(items) != 0 {
		rows := slices.Clone(items)
		c.show = func() { popup(rows) }
	}
}

func (c *trayMenuClicks) setPrimary(fn func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.primary = fn
}

func (c *trayMenuClicks) setSecondary(fn func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.secondary = fn
}

func (c *trayMenuClicks) primaryClicked() { c.click(false) }

func (c *trayMenuClicks) secondaryClicked() { c.click(true) }

func (c *trayMenuClicks) click(secondary bool) {
	c.mu.Lock()
	action := c.show
	if action == nil {
		action = c.primary
		if secondary {
			action = c.secondary
		}
	}
	c.mu.Unlock()
	if action != nil {
		action()
	}
}
