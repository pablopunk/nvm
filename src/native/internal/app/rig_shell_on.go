//go:build automation

package app

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"

	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// signInBrowser is the rig's opener of MCP sign-in pages. The rig cannot drive a real browser, so an address on this
// computer (a sign-in page of the rig's fake OAuth server) is fetched the way a browser that approves at once would
// follow it, redirects included, back to the app's loopback receiver. Every other address is only recorded, never
// opened. The Shell port itself stays as it is, so its optional capabilities keep working.
func (p *App) signInBrowser() toolservers.URLOpener {
	return rigBrowser{recorder: rigSystem{logPath: os.Getenv(rigCallLogEnv)}}
}

type rigBrowser struct {
	recorder rigSystem
}

func (r rigBrowser) OpenURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return err
	}
	_ = r.recorder.record("OpenURL " + parsed.Scheme + "://" + parsed.Host + parsed.Path)
	if parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "localhost" {
		return nil
	}
	resp, err := http.Get(raw)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the rig browser got HTTP %d", resp.StatusCode)
	}
	return nil
}
