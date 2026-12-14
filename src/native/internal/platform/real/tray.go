package real

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// trayHost creates tray items through MyGo.
type trayHost struct{}

// NewTray creates a tray item with its title and tooltip. Its icon is set afterwards with SetIcon.
func (trayHost) NewTray(opts platform.TrayOptions) (platform.Tray, error) {
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: opts.ID, Title: opts.Title, ToolTip: opts.ToolTip})
	if err != nil {
		return nil, err
	}
	showAgainIfDraggedOutBefore(tray)
	item := &nativeTray{tray: tray}
	if runtime.GOOS == "darwin" {
		// AppKit can block in NSStatusItem.setMenu: while the menu bar
		// scene is connecting during startup. Show the menu on click.
		item.menuClicks = &trayMenuClicks{}
		tray.OnClick(item.menuClicks.primaryClicked)
		tray.OnRightClick(item.menuClicks.secondaryClicked)
	}
	return item, nil
}

// showAgainIfDraggedOutBefore brings back an icon macOS remembers hidden from an earlier launch, so an app with no
// other window is never left without a way in.
func showAgainIfDraggedOutBefore(tray *mygo.Tray) {
	if !tray.Visible() {
		tray.SetVisible(true)
	}
}

// nativeTray wraps a MyGo tray item.
type nativeTray struct {
	tray       *mygo.Tray
	menuClicks *trayMenuClicks
}

// SetTitle changes the text next to the icon.
func (t *nativeTray) SetTitle(title string) {
	t.tray.SetTitle(title)
}

// SetToolTip changes the hover text without recreating the item.
func (t *nativeTray) SetToolTip(tip string) {
	t.tray.SetToolTip(tip)
}

// SetMenu replaces the click menu. An empty list removes it.
func (t *nativeTray) SetMenu(items []platform.MenuItem) {
	if t.menuClicks != nil {
		t.menuClicks.setMenu(items, t.PopUpMenu)
		return
	}
	if len(items) == 0 {
		t.tray.SetMenu(nil)
		return
	}
	t.tray.SetMenu(mygo.NewMenu(convertMenuItems(items)))
}

// SetIcon sets the PNG icon; MyGo tints a template icon to the menu bar on macOS.
func (t *nativeTray) SetIcon(png []byte, template bool) error {
	if len(png) == 0 {
		return nil
	}
	return t.tray.SetIcon(png, template)
}

// OnBar reports whether the icon has a size on the bar. macOS gives one it keeps off the bar no window, and so no size.
// The other systems place icons themselves and may report no size for one they show.
func (t *nativeTray) OnBar() bool {
	if runtime.GOOS != "darwin" {
		return true
	}
	bounds := t.tray.Bounds()
	return bounds.Width > 0 && bounds.Height > 0
}

// Dark reports whether the bar the icon sits on is dark.
func (t *nativeTray) Dark() bool {
	return barIsDark(t.tray)
}

// OnAppearanceChange forwards MyGo's appearance callback.
func (t *nativeTray) OnAppearanceChange(fn func()) {
	t.tray.OnAppearanceChange(fn)
}

// OnPrimaryClick registers the action for a click when there is no menu.
func (t *nativeTray) OnPrimaryClick(fn func()) {
	if t.menuClicks != nil {
		t.menuClicks.setPrimary(fn)
		return
	}
	t.tray.OnClick(fn)
}

// OnSecondaryClick registers the action for a right click when there is no menu.
func (t *nativeTray) OnSecondaryClick(fn func()) {
	if t.menuClicks != nil {
		t.menuClicks.setSecondary(fn)
		return
	}
	t.tray.OnRightClick(fn)
}

// PopUpMenu pops the rows up at the pointer, as the menu of a right click.
func (t *nativeTray) PopUpMenu(items []platform.MenuItem) {
	if len(items) == 0 {
		return
	}
	mygo.NewMenu(convertMenuItems(items)).Popup(nil)
}

// OpenPopover creates the popover as a MyGo flyout under the icon: on macOS an NSPopover that closes as the user clicks
// elsewhere, and elsewhere a focusable flyout that closes the same way. The content is the ui.View of the palette.
func (t *nativeTray) OpenPopover(opts platform.PopoverOptions, content any) (platform.Popover, error) {
	view, ok := content.(*ui.Content)
	if !ok {
		return nil, fmt.Errorf("popover content is %T, want the native UI of a ui.View", content)
	}
	return mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      t.tray,
		Placement: mygo.PlacementBottom,
		Width:     opts.Width,
		Height:    opts.Height,
		Focusable: true,
		Popover:   true,
		Hidden:    true,
		Content:   view,
	}), nil
}

// Close removes the item from the menu bar or tray.
func (t *nativeTray) Close() {
	t.tray.Destroy()
}

// convertMenuItems maps the port's rows onto MyGo menu items. Actions run without the window argument
// MyGo passes, which the port does not expose.
func convertMenuItems(items []platform.MenuItem) []*mygo.MenuItem {
	converted := make([]*mygo.MenuItem, 0, len(items))
	for _, item := range items {
		if item.Separator {
			converted = append(converted, mygo.Separator())
			continue
		}
		converted = append(converted, convertMenuItem(item))
	}
	return converted
}

// convertMenuItem maps one row, wiring its action to MyGo's click callback. An icon MyGo cannot decode is left out,
// so the row shows its label alone.
func convertMenuItem(item platform.MenuItem) *mygo.MenuItem {
	action := item.Action
	converted := &mygo.MenuItem{
		ID:          item.ID,
		Label:       item.Label,
		Disabled:    item.Disabled,
		Accelerator: item.Accelerator,
		Icon:        convertMenuIcon(item.Icon),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if action != nil {
				action()
			}
		},
	}
	if item.Checkable {
		converted.Type = mygo.MenuItemCheckbox
		converted.Checked = item.Checked
	}
	if len(item.Submenu) > 0 {
		converted.Submenu = convertMenuItems(item.Submenu)
	}
	return converted
}

// convertMenuIcon maps a row's icon to MyGo's, or nil when there is none or MyGo cannot decode it.
func convertMenuIcon(icon *platform.MenuIcon) *mygo.MenuIcon {
	if icon == nil {
		return nil
	}
	converted, err := mygo.NewMenuIcon(icon.PNG, icon.Template)
	if err != nil {
		return nil
	}
	return converted
}
