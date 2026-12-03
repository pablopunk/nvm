package portable

// MenuBarStyle is one menuBarIconStyle value and the name the settings page gives it.
type MenuBarStyle struct{ Value, Title string }

// DefaultMenuBarStyle is the menuBarIconStyle of an app whose config.json names none.
const DefaultMenuBarStyle = "dot-bolt"

// MenuBarStyleNone is the menuBarIconStyle value that shows no Nevermind item in the bar.
const MenuBarStyleNone = "none"

// MenuBarStyles are the menuBarIconStyle values, in the order the settings page lists them.
var MenuBarStyles = []MenuBarStyle{
	{Value: DefaultMenuBarStyle, Title: "Dot Bolt"},
	{Value: "bolt-filled", Title: "Filled Bolt"},
	{Value: "bolt-outline", Title: "Bolt Outline"},
	{Value: "emoji", Title: "Emoji ⚡"},
	{Value: "app-icon", Title: "App Icon"},
	{Value: "gold-dot-bolt", Title: "Gold Dot Bolt"},
	{Value: "gold-outline", Title: "Gold Bolt Outline"},
	{Value: "gold-filled", Title: "Gold Bolt"},
	{Value: "gold-glossy", Title: "Glossy Gold Bolt"},
	{Value: MenuBarStyleNone, Title: "None"},
}
