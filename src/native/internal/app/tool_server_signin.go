package app

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// toolServerSignInTimeout bounds one sign-in: discovery, the user in the browser, and the token exchange.
const toolServerSignInTimeout = 6 * time.Minute

// signInToolServer runs the host's OAuth sign-in for the row the user chose, off the UI thread: the browser opens on the
// server's sign-in page and the palette says so; the outcome comes back as a toast, and the list shows "Signing in"
// meanwhile when it refreshes. This is the only path that starts a sign-in.
func (p *App) signInToolServer(h search.Host, host *toolservers.Host, credential api.ToolServerCredential) {
	h.Toast("Finish signing in to " + credential.Server + " in your browser")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), toolServerSignInTimeout)
		defer cancel()
		err := host.SignIn(ctx, toolservers.SignInFromMCPServers, credential.Server, credential.Plan)
		if err != nil {
			log.Println("tool servers: sign-in to", credential.Server, "failed:", err)
		}
		p.onUI(func() {
			if err != nil {
				h.Toast(err.Error())
				return
			}
			h.Toast("Signed in to " + credential.Server)
		})
	}()
}

// toolServerClientIDView is the host-owned masked prompt for the OAuth client ID a server's sign-in service needs. The
// text is never remembered, learned or drafted, and the extension never sees it.
func (p *App) toolServerClientIDView(host *toolservers.Host, credential api.ToolServerCredential) *palette.View {
	save := search.Item{
		ID: "tool-server-client-id:save", Title: "Save Client ID", Subtitle: "Sent only to the sign-in service of " + credential.Server,
		Icon: "id-card",
		Actions: []search.Action{{Title: "Save", Dismiss: search.DismissNever, Run: func(h search.Host) {
			p.storeToolServerClientID(h, host, credential, h.Query())
		}}},
	}
	return &palette.View{
		Title: "Set OAuth Client ID", Placeholder: "Client ID for " + credential.Server, Concealed: true,
		Search: func(string) []search.Item { return []search.Item{save} },
	}
}

func (p *App) storeToolServerClientID(h search.Host, host *toolservers.Host, credential api.ToolServerCredential, value string) {
	if strings.TrimSpace(value) == "" {
		h.Toast("Type the client ID first")
		return
	}
	typed := []byte(value)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), toolServerCredentialTimeout)
		defer cancel()
		err := host.StoreOAuthClientID(ctx, credential.Server, credential.Plan, typed)
		clear(typed)
		p.onUI(func() {
			if err != nil {
				h.Toast(err.Error())
				return
			}
			h.Toast("Client ID saved; choose Sign In")
			h.SetQuery("")
			h.Pop()
		})
	}()
}
