package child

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// remoteSystem reads host metadata. The api has no error results here, so a failed exchange reads as the zero value:
// no OS name, no capability and empty labels, which omit the rows that depend on them.
type remoteSystem struct {
	link *hostLink
}

func (s remoteSystem) OS() string {
	var name string
	_ = s.link.Call(protocol.ServiceSystem, protocol.OpOS, nil, &name)
	return name
}

func (s remoteSystem) HasCapability(name string) bool {
	var has bool
	_ = s.link.Call(protocol.ServiceSystem, protocol.OpHasCapability, protocol.CapabilityArgs{Name: name}, &has)
	return has
}

func (s remoteSystem) Labels() api.SystemLabels {
	var labels api.SystemLabels
	_ = s.link.Call(protocol.ServiceSystem, protocol.OpLabels, nil, &labels)
	return labels
}

func (s remoteSystem) SettingsPanes() []api.SettingsPane {
	var panes []api.SettingsPane
	_ = s.link.Call(protocol.ServiceSystem, protocol.OpSettingsPanes, nil, &panes)
	return panes
}

func (s remoteSystem) Places() []api.Place {
	var places []api.Place
	_ = s.link.Call(protocol.ServiceSystem, protocol.OpPlaces, nil, &places)
	return places
}

// Notify asks the host to show a notification. The host refuses it when the extension did not declare notify.
func (s remoteSystem) Notify(title, body string) error {
	return s.link.Call(protocol.ServiceSystem, protocol.OpNotify, protocol.NotifyArgs{Title: title, Body: body}, nil)
}

// NotifyWith asks the host to show a notification whose click runs one of this extension's commands.
func (s remoteSystem) NotifyWith(notification api.Notification) error {
	args := protocol.NotifyArgs{Title: notification.Title, Body: notification.Body, Action: notification.Action}
	return s.link.Call(protocol.ServiceSystem, protocol.OpNotify, args, nil)
}

// Permissions reads the OS permissions the platform lists. A failed exchange reads as none.
func (s remoteSystem) Permissions() []api.PermissionStatus {
	var permissions []api.PermissionStatus
	_ = s.link.Call(protocol.ServiceSystem, protocol.OpPermissions, nil, &permissions)
	return permissions
}

// RequestPermission asks the host to show the OS prompt for a permission kind.
func (s remoteSystem) RequestPermission(kind string) error {
	return s.link.Call(protocol.ServiceSystem, protocol.OpRequestPermission, protocol.PermissionArgs{Kind: kind}, nil)
}

// OpenPermissionPane asks the host to open the settings pane of a permission kind.
func (s remoteSystem) OpenPermissionPane(kind string) error {
	return s.link.Call(protocol.ServiceSystem, protocol.OpOpenPermissionPane, protocol.PermissionArgs{Kind: kind}, nil)
}

// remoteShortcuts reads the shortcut table. A failed exchange reads as an empty table.
type remoteShortcuts struct {
	link *hostLink
}

func (s remoteShortcuts) List() []api.ShortcutRecord {
	var records []api.ShortcutRecord
	_ = s.link.Call(protocol.ServiceShortcuts, protocol.OpList, nil, &records)
	return records
}

func (s remoteShortcuts) Palette() api.ShortcutRecord {
	var record api.ShortcutRecord
	_ = s.link.Call(protocol.ServiceShortcuts, protocol.OpPalette, nil, &record)
	return record
}

// Aliases reads the aliases of the actions under prefix. A failed exchange reads as none.
func (s remoteShortcuts) Aliases(prefix string) map[string][]string {
	var aliases map[string][]string
	_ = s.link.Call(protocol.ServiceShortcuts, protocol.OpAliases, protocol.PrefixArgs{Prefix: prefix}, &aliases)
	return aliases
}

// Bindable lists every command that can take a shortcut. A failed exchange reads as none.
func (s remoteShortcuts) Bindable() []api.ShortcutRecord {
	var records []api.ShortcutRecord
	_ = s.link.Call(protocol.ServiceShortcuts, protocol.OpBindable, nil, &records)
	return records
}

// Set asks the host to bind accelerator as actionID's shortcut and returns the record it bound.
func (s remoteShortcuts) Set(actionID, accelerator string) (api.ShortcutRecord, error) {
	var record api.ShortcutRecord
	err := s.link.Call(protocol.ServiceShortcuts, protocol.OpSet, protocol.ShortcutArgs{ActionID: actionID, Accelerator: accelerator}, &record)
	return record, err
}

// Remove asks the host to drop the user's shortcut of actionID.
func (s remoteShortcuts) Remove(actionID string) error {
	return s.link.Call(protocol.ServiceShortcuts, protocol.OpRemove, protocol.ShortcutArgs{ActionID: actionID}, nil)
}

// AddAlias asks the host to make alias find actionID in the root search.
func (s remoteShortcuts) AddAlias(actionID, alias string) error {
	return s.link.Call(protocol.ServiceShortcuts, protocol.OpAddAlias, protocol.AliasArgs{ActionID: actionID, Alias: alias}, nil)
}

// RemoveAlias asks the host to delete alias from the action that has it.
func (s remoteShortcuts) RemoveAlias(alias string) error {
	return s.link.Call(protocol.ServiceShortcuts, protocol.OpRemoveAlias, protocol.AliasArgs{Alias: alias}, nil)
}

// remoteAccount reads whether the palette is signed in. A failed exchange reads as signed out.
type remoteAccount struct {
	link *hostLink
}

func (a remoteAccount) SignedIn() bool {
	var signedIn bool
	_ = a.link.Call(protocol.ServiceAccount, protocol.OpSignedIn, nil, &signedIn)
	return signedIn
}
