package toolservers

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// signInWait bounds how long a sign-in waits for the browser to come back.
const signInWait = 5 * time.Minute

// loopbackCallbackPath is the one path the redirect receiver answers.
const loopbackCallbackPath = "/oauth/callback"

// acceptSignInAnswer judges the browser's redirect: it must carry this sign-in's state, compared in constant time, and
// an authorization code rather than an error.
func acceptSignInAnswer(state string) func(url.Values) error {
	return func(query url.Values) error {
		switch {
		case subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state)) != 1:
			return ErrSignInStateCheck
		case query.Get("error") != "":
			return tokenGrantRefused{code: tokenErrorCode(query.Get("error"), 400)}
		case query.Get("code") == "":
			return fmt.Errorf("%w: no authorization code came back", ErrSignInRefused)
		}
		return nil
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
