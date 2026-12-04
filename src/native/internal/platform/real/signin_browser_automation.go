//go:build automation

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// PlaintextLoopbackSignIn is on in automation builds, whose fake sign-in service runs on this computer over http.
const PlaintextLoopbackSignIn = true

// SignInBrowser is the automation browser: the rig cannot drive a real one, so sign-in pages on this computer are
// followed like a browser that approves at once (platform.LoopbackSignInFollower).
func SignInBrowser(platform.Shell) platform.SignInBrowser {
	return platform.LoopbackSignInFollower{}
}
