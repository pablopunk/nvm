// Package desktop is the contract between Nevermind and the desktop session it runs in: a compositor whose own config
// can run Nevermind's shortcuts and draw its windows. The app asks for what it wants in neutral terms, and an adapter
// in a folder below decides how its desktop does it. Everything a desktop needs, its name included, stays in its folder.
//
// To add a desktop, write an adapter in internal/desktop/<name> and list it in internal/desktop/session. A session no
// adapter knows gets None, so the app never checks which desktop it runs on.
//
// A bug that shows on one desktop but comes from Nevermind is fixed where it is, not here.
//
// Layer: shortcuts.
package desktop
