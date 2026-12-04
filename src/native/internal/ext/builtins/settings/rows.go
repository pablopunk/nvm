package settings

import (
	"encoding/base64"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/dictation"
	"github.com/pablopunk/nvm/native/internal/portable"
	"github.com/pablopunk/nvm/native/internal/portable/menubarglyphs"
)

// Row ids the host draws its own text for: the shortcut's status, the account, the updates and the config folder path.
// The rows themselves are declared here.
const (
	RowDictation    = "dictation"
	RowUpdates      = "updates"
	RowAccount      = "account"
	RowConfigFolder = "configFolder"
)

// Host actions the rows run, named by ActionHost ops.
const (
	opDictationSettings = "dictation-settings"
	opUpdates           = "updates"
	opAccountPage       = "account-page"
	opConfigFolder      = "config-folder"
)

// clipboardLimits are the sizes the clipboard history size setting accepts, titled with their unit so the page and an
// approval question read "300 items", not a bare number.
var clipboardLimits = []api.SettingChoice{
	{Value: "50", Title: "50 items"}, {Value: "300", Title: "300 items"}, {Value: "500", Title: "500 items"}, {Value: "1000", Title: "1000 items"},
}

// updateChannels are the channels the update channel setting accepts.
var updateChannels = []api.SettingChoice{{Value: "stable", Title: "Stable"}, {Value: "nightly", Title: "Nightly"}, {Value: "dev", Title: "Dev"}}

// menuBarStyles are the menu bar icon styles the app draws.
var menuBarStyles = menuBarStyleChoices()

func menuBarStyleChoices() []api.SettingChoice {
	choices := make([]api.SettingChoice, 0, len(portable.MenuBarStyles))
	for _, style := range portable.MenuBarStyles {
		choices = append(choices, api.SettingChoice{Value: style.Value, Title: style.Title})
	}
	return choices
}

// menuBarStyleChoicesWithPictures are the declared styles, each with the glyph the menu bar draws for it. Only the
// settings row carries the pictures; the declaration stays small for everything else that reads it.
func menuBarStyleChoicesWithPictures() []api.SettingChoice {
	choices := declaredChoices(SettingMenuBarIconStyle)
	pictured := make([]api.SettingChoice, len(choices))
	for i, choice := range choices {
		choice.Icon, choice.Image = hiddenMenuBarIcon(choice.Value), menuBarStylePicture(choice.Value)
		pictured[i] = choice
	}
	return pictured
}

// menuBarStylePicture is the style's menu bar glyph, in the variant for the palette's appearance, or nil for None.
func menuBarStylePicture(style string) *api.Image {
	light, dark := menubarglyphs.Themed(style)
	if light == nil {
		return nil
	}
	return &api.Image{Light: pngDataURL(light), Dark: pngDataURL(dark), Shape: api.ShapeSquare}
}

func hiddenMenuBarIcon(style string) string {
	if style == portable.MenuBarStyleNone {
		return "x"
	}
	return ""
}

func pngDataURL(data []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// pageRows are the rows of the settings page, in the order the native page showed them. The Launch at Login row is
// listed only where the OS can start the app at sign-in.
func pageRows(launchAtLoginSupported bool) []api.SettingRow {
	rows := []api.SettingRow{
		{ID: SettingPaletteShortcut, Kind: api.SettingRowRecorder, Setting: SettingPaletteShortcut, Title: "Open Nevermind Shortcut",
			Subtitle: "Optional global keyboard shortcut to open the palette", Icon: "keyboard", ActionTitle: "Change…"},
		{ID: SettingHyperKey, Kind: api.SettingRowRecorder, Setting: SettingHyperKey, Title: "Hyper Key",
			Subtitle: "Key combination displayed as Hyper in shortcut labels", Icon: "command", ActionTitle: "Change…"},
		{ID: SettingSearchEngine, Kind: api.SettingRowChoice, Setting: SettingSearchEngine, Title: "Default Search Engine", Icon: "search",
			ActionTitle: "Choose Engine", Choices: declaredChoices(SettingSearchEngine)},
		{ID: SettingClipboardHistory, Kind: api.SettingRowToggle, Setting: SettingClipboardHistory, Title: "Clipboard History", Icon: "clipboard",
			ActionTitle: "Toggle", Also: []api.SettingRow{{ID: SettingClipboardLinkPreviews, Kind: api.SettingRowToggle, Setting: SettingClipboardLinkPreviews, Title: "Link Previews", ActionTitle: "Link Previews"}}},
		{ID: SettingClipboardLimit, Kind: api.SettingRowChoice, Setting: SettingClipboardLimit, Title: "Clipboard History Size", Icon: "clipboard",
			ActionTitle: "Choose Size", Choices: declaredChoices(SettingClipboardLimit)},
		{ID: SettingClipboardRootList, Kind: api.SettingRowToggle, Setting: SettingClipboardRootList, Title: "Show Clipboard Items in Root List",
			Subtitle: "Show copied items inline in the root list", Icon: "clipboard", ActionTitle: "Toggle"},
		{ID: SettingClipboardRootSearch, Kind: api.SettingRowToggle, Setting: SettingClipboardRootSearch, Title: "Show Clipboard Items in Root Search",
			Subtitle: "Show copied items when searching from the root list", Icon: "clipboard", ActionTitle: "Toggle"},
		{ID: SettingAIChatsRootList, Kind: api.SettingRowToggle, Setting: SettingAIChatsRootList, Title: "Show AI Chats in Root List",
			Subtitle: "Show recent AI chats in the root list", Icon: "sparkles", ActionTitle: "Toggle"},
		{ID: RowDictation, Kind: api.SettingRowAction, Title: "Dictation", Icon: "mic", Action: hostAction(opDictationSettings, "Open"),
			Shows: sharedDictationDevice()},
	}
	if launchAtLoginSupported {
		rows = append(rows, api.SettingRow{ID: SettingLaunchAtLogin, Kind: api.SettingRowToggle, Setting: SettingLaunchAtLogin, Title: "Launch at Login",
			Icon: "power", ActionTitle: "Toggle"})
	}
	return append(rows,
		api.SettingRow{ID: SettingDiagnostics, Kind: api.SettingRowToggle, Setting: SettingDiagnostics, Title: "Send Technical Diagnostics",
			Subtitle: "Errors, usage and performance, without prompts or clipboard content", Icon: "shield-check", ActionTitle: "Toggle"},
		api.SettingRow{ID: RowUpdates, Kind: api.SettingRowAction, Title: "Updates", Icon: "rotate-ccw", Action: hostAction(opUpdates, "Open")},
		api.SettingRow{ID: SettingUpdateChannel, Kind: api.SettingRowChoice, Setting: SettingUpdateChannel, Title: "Update Channel", Icon: "shield-check",
			ActionTitle: "Choose Channel", Choices: declaredChoices(SettingUpdateChannel)},
		api.SettingRow{ID: SettingMenuBarIconStyle, Kind: api.SettingRowChoice, Setting: SettingMenuBarIconStyle, Title: "Menu Bar Icon Style",
			Subtitle: "How the Nevermind icon looks in the menu bar, or None to hide it", Icon: "zap", ActionTitle: "Choose Style", Choices: menuBarStyleChoicesWithPictures()},
		api.SettingRow{ID: RowAccount, Kind: api.SettingRowAction, Title: "Account", Icon: "user", Action: hostAction(opAccountPage, "Open")},
		api.SettingRow{ID: RowConfigFolder, Kind: api.SettingRowAction, Title: "Open Config Folder", Icon: "folder", Action: hostAction(opConfigFolder, "Open")},
	)
}

// sharedDictationDevice is the setting the dictation built-in publishes the microphone's title under. The Dictation row
// shows it, so the choice reads here without the Settings built-in knowing how dictation stores it.
func sharedDictationDevice() *api.SettingRef {
	return &api.SettingRef{Extension: dictation.ID, Setting: dictation.SettingDevice}
}

func hostAction(op, title string) *api.Action {
	return &api.Action{Kind: api.ActionHost, Op: op, Title: title}
}
