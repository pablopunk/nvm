package platform

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// SignInBrowser is the intent "show the user an OAuth sign-in page". The real one opens the default browser; the host
// never drives it. ctx is the sign-in's: an implementation that waits on the page ends with it.
type SignInBrowser interface {
	OpenSignInPage(ctx context.Context, url string) error
}

// ShellSignInBrowser opens sign-in pages with the Shell's default browser.
type ShellSignInBrowser struct{ Shell Shell }

// OpenSignInPage opens url in the default browser and returns at once.
func (b ShellSignInBrowser) OpenSignInPage(_ context.Context, url string) error {
	return b.Shell.OpenURL(url)
}

// signInFollowTimeout bounds one page load of LoopbackSignInFollower.
const signInFollowTimeout = 30 * time.Second

// LoopbackSignInFollower stands in for a browser where none can be driven (automation builds and the rig): it loads a
// sign-in page on this computer, such as the rig's fake service that approves at once, and follows its redirects back
// to the app's loopback receiver, within ctx and a page timeout. A page anywhere else is refused, never loaded.
type LoopbackSignInFollower struct{}

// OpenSignInPage follows url like a browser that approves at once.
func (LoopbackSignInFollower) OpenSignInPage(ctx context.Context, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "localhost") {
		return fmt.Errorf("the automation browser opens only pages on this computer")
	}
	ctx, cancel := context.WithTimeout(ctx, signInFollowTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: signInFollowTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("the automation browser could not load the sign-in page")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the automation browser got HTTP %d", resp.StatusCode)
	}
	return nil
}
