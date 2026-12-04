package toolservers

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/url"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// signInWait bounds how long a sign-in waits for the browser to come back.
const signInWait = 5 * time.Minute

// loopbackCallbackPath is the one path the redirect receiver answers.
const loopbackCallbackPath = "/oauth/callback"

// belongsToSignIn tells this sign-in's redirect from any other: it carries this sign-in's state, compared in constant
// time. Another redirect leaves the sign-in waiting.
func belongsToSignIn(state string) func(url.Values) bool {
	return func(query url.Values) bool {
		return subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state)) == 1
	}
}

// waitForSignInAnswer waits for the redirect at most signInWait.
func waitForSignInAnswer(ctx context.Context, receiver *platform.LoopbackRedirect) (url.Values, error) {
	ctx, cancel := context.WithTimeout(ctx, signInWait)
	defer cancel()
	answer, err := receiver.Wait(ctx)
	if errors.Is(err, platform.ErrLoopbackRedirectClosed) {
		return nil, ErrSignInCancelled
	}
	return answer, err
}
