//go:build !darwin && !linux

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// newNowPlaying omits the capability where no player reader exists.
func newNowPlaying(platform.Helper) platform.NowPlaying { return nil }
