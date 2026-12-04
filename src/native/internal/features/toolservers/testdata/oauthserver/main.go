// Command oauthserver is the dev-only remote MCP server that asks for OAuth, with its own authorization server, that
// the rig's sign-in journey connects to. It prints its MCP URL on the first line and serves until it is stopped. Its
// sign-in page approves at once, so the rig's URL opener, which follows a local page like a browser, signs in. It is
// never packaged: it lives in testdata and is built only by the rig.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
)

func main() {
	server := oauthmcp.New(oauthmcp.Options{ExpiresIn: 3600})
	defer server.Close()
	fmt.Println(server.MCPURL)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
}
