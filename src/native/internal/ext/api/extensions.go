package api

// ExtensionRecord is one installed extension. Built-ins, always on, are listed only when they have a menu bar item.
type ExtensionRecord struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Enabled      bool   `json:"enabled"`
	BuiltIn      bool   `json:"builtIn,omitempty"`
	HasMenuBar   bool   `json:"hasMenuBar,omitempty"`
	MenuBarShown bool   `json:"menuBarShown,omitempty"`
	// HasWidgets is set when the extension draws cards under the root search field. WidgetsShown says whether the user
	// shows them, and WidgetPlace is their place in the strip, from 1, among the extensions that have widgets.
	HasWidgets   bool     `json:"hasWidgets,omitempty"`
	WidgetsShown bool     `json:"widgetsShown,omitempty"`
	WidgetPlace  int      `json:"widgetPlace,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

// Extensions lists extensions and turns them off. List needs the extensions capability; changes need extensions.write
// and a palette action, and refuse built-ins and the caller. OpenReview shows a disabled extension's review and returns
// at once; only the user enables the extension there. SetWidgets shows or hides an extension's cards under the root
// search field, and OrderWidgets puts the named extensions' cards first, in that order, ahead of the rest.
type Extensions interface {
	List() []ExtensionRecord
	Disable(id string) error
	OpenReview(id string) error
	SetMenuBarItem(id string, shown bool) error
	SetWidgets(id string, shown bool) error
	OrderWidgets(ids []string) error
}
