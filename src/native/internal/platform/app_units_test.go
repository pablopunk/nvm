package platform

import "testing"

// A launch unit names exactly one desktop ID: the ID as a launcher, an ID that only starts the same, an unescaped dash,
// an empty launcher, or a unit of another shape attributes nothing.
func TestALaunchUnitNamesExactlyOneDesktopID(t *testing.T) {
	id := EscapeUnitName("org.example.editor-app")
	for unit, want := range map[string]bool{
		`app-gnome-org.example.editor\x2dapp-4242.scope`:   true,
		`app-org.example.editor\x2dapp-4242.scope`:         true,
		`app-flatpak-org.example.editor\x2dapp@3.service`:  true,
		`app-org.example.editor\x2dapp.service`:            true,
		`app-org.example.editor\x2dapp-other-4242.scope`:   false,
		`app-org.example.editor\x2dapp\x2dbeta-4242.scope`: false,
		"app-gnome-org.example.editor-app-4242.scope":      false,
		`app-gnome-org.example.editor\x2dapp.scope`:        false,
		`app--org.example.editor\x2dapp-4242.scope`:        false,
		`app--org.example.editor\x2dapp.service`:           false,
		`session-org.example.editor\x2dapp-4242.scope`:     false,
		`app-gnome-org.example.editor\x2dapp-4242.slice`:   false,
		"": false,
	} {
		if got := UnitLaunchedDesktopID(unit, id); got != want {
			t.Errorf("unit %q for %q = %v, want %v", unit, id, got, want)
		}
	}
}

// A control group counts at any depth of the launch unit, and a snap's scope counts for its snap_app desktop ID.
func TestAControlGroupInALaunchUnitNamesItsDesktopID(t *testing.T) {
	const slice = "/user.slice/user-1000.slice/user@1000.service/app.slice/"
	for _, c := range []struct {
		group, id string
		want      bool
	}{
		{slice + `app-gnome-org.example.editor\x2dapp-4242.scope`, "org.example.editor-app", true},
		{slice + `app-gnome-org.example.editor\x2dapp-4242.scope/workers`, "org.example.editor-app", true},
		{slice + AppLaunchScope(NevermindLaunchUnitLauncher, "org.example.editor-app", "7"), "org.example.editor-app", true},
		{slice + "snap.firefox.firefox-0f1e2d3c-4b5a-6978-8a9b-0c1d2e3f4a5b.scope", "firefox_firefox", true},
		{slice + "snap.firefox.geckodriver-0f1e2d3c-4b5a-6978-8a9b-0c1d2e3f4a5b.scope", "firefox_firefox", false},
		{slice + "snap.firefox.firefox-1234.scope", "firefox_firefox", false},
		{slice + "snap.firefox.firefox-0f1e2d3c-4b5a-6978-8a9b-0c1d2e3f4a5b.scope", "firefox", false},
		{slice + "snap.firefox_test.firefox-0f1e2d3c-4b5a-6978-8a9b-0c1d2e3f4a5b.scope", "firefox+test_firefox", true},
		{slice + "snap.firefox.firefox-0f1e2d3c-4b5a-6978-8a9b-0c1d2e3f4a5b.scope", "firefox+test_firefox", false},
		{slice + "snap.firefox_test.firefox-0f1e2d3c-4b5a-6978-8a9b-0c1d2e3f4a5b.scope", "firefox_firefox", false},
		// A D-Bus activated app runs in the bus's own unit, whose shape differs between buses, so it is never the app's.
		{slice + "dbus-:1.2-org.example.editor\\x2dapp@0.service", "org.example.editor-app", false},
		{slice + "app-dbus\\x2d:1.2\\x2dorg.example.editor\\x2dapp@0.service", "org.example.editor-app", false},
		{"/user.slice/user-1000.slice/session-2.scope", "org.example.editor-app", false},
		{slice + `app-gnome-org.example.editor\x2dapp-4242.scope`, "", false},
	} {
		if got := ControlGroupLaunchedDesktopID(c.group, c.id); got != c.want {
			t.Errorf("%s for %q = %v, want %v", c.group, c.id, got, c.want)
		}
	}
}

// A desktop file ID is the entry's path below its applications folder, with slashes as dashes.
func TestTheDesktopFileIDOfAnEntry(t *testing.T) {
	for entry, want := range map[string]string{
		"/usr/share/applications/org.gnome.TextEditor.desktop":        "org.gnome.TextEditor",
		"/home/u/.local/share/applications/kde/org.kde.kate.desktop":  "kde-org.kde.kate",
		"/var/lib/snapd/desktop/applications/firefox_firefox.desktop": "firefox_firefox",
		"/usr/share/applications/../applications/editor.desktop":      "",
		"usr/share/applications/editor.desktop":                       "",
		"/opt/editor/editor.desktop":                                  "",
		"/usr/share/applications/editor":                              "",
	} {
		if got := DesktopFileID(entry); got != want {
			t.Errorf("ID of %s = %q, want %q", entry, got, want)
		}
	}
	if got, want := EscapeUnitName(".hidden-app"), `\x2ehidden\x2dapp`; got != want {
		t.Errorf("escaped = %q, want %q", got, want)
	}
}
