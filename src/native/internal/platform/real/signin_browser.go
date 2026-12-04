//go:build !automation

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// PlaintextLoopbackSignIn is off in shipped builds: a tool server's sign-in service must use https.
const PlaintextLoopbackSignIn = false

// SignInBrowser opens OAuth sign-in pages in the default browser.
func SignInBrowser(shell platform.Shell) platform.SignInBrowser {
	if shell == nil {
		return nil
	}
	return platform.ShellSignInBrowser{Shell: shell}
}
