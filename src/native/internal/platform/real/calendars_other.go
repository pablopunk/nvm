//go:build !darwin

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// newCalendars omits the capability where the OS keeps no calendar store the app can read.
func newCalendars(platform.Helper) platform.Calendars { return nil }
