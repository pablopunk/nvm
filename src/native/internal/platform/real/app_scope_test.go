package real

import "testing"

func TestAppScopeDesktopIDReadsSystemdAppUnits(t *testing.T) {
	cases := map[string]struct {
		record string
		id     string
		ok     bool
	}{
		"gnome scope":            {"0::/user.slice/user-1000.slice/user@1000.service/app.slice/app-gnome-org.gnome.Notes-4242.scope\n", "org.gnome.Notes", true},
		"scope with no launcher": {"0::/user.slice/user@1000.service/app.slice/app-org.gnome.Notes-77.scope", "org.gnome.Notes", true},
		"escaped hyphen":         {"0::/user.slice/user@1000.service/app.slice/app-gnome-google\\x2dchrome-9.scope", "google-chrome", true},
		"service instance":       {"0::/user.slice/user@1000.service/app.slice/app-kde-org.kde.kate@a1b2.service", "org.kde.kate", true},
		"terminal session":       {"0::/user.slice/user-1000.slice/session-2.scope", "", false},
		"legacy cgroup only":     {"1:name=systemd:/user.slice/app-gnome-org.gnome.Notes-1.scope", "", false},
		"bad escape":             {"0::/app.slice/app-gnome-bad\\xZZ-1.scope", "", false},
	}
	for name, tc := range cases {
		id, ok := appScopeDesktopID(tc.record)
		if id != tc.id || ok != tc.ok {
			t.Errorf("%s: appScopeDesktopID = %q, %v; want %q, %v", name, id, ok, tc.id, tc.ok)
		}
	}
}
