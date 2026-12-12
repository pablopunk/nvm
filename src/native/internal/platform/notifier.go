package platform

// Notifier is the intent "tell the user something happened while the app is in the background", such
// as a timer finishing. Desktop notifications may be turned off by the user or the OS; that returns
// ErrDenied. Every OS supports it on the platforms the app ships to.
type Notifier interface {
	// Show displays a notification with a title and a body.
	Show(title, body string) error
	// Post displays a notification that can be clicked. The click is reported to OnClick with the notice's ID, also
	// when the app was quit and started again between the notification and the click.
	Post(notice Notice) error
	// OnClick calls fn with the ID of each notification the user clicks. The returned function stops the calls.
	OnClick(fn func(id string)) (off func())
}

// Notice is a notification that reports its click. ID names it for OnClick; a notice posted with the ID of one still
// shown replaces that one.
type Notice struct {
	ID    string
	Title string
	Body  string
}
