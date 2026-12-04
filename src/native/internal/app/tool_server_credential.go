package app

import (
	"context"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// toolServerCredentialTimeout bounds the plan check and keychain write of one credential entry.
const toolServerCredentialTimeout = 10 * time.Second

// toolServerBuiltInOnly refuses the host-owned MCP server pages to anything but a built-in extension.
const toolServerBuiltInOnly = "Only built-in extensions can ask for MCP server credentials or config"

// askToolServerCredential is the host-owned secret-entry action: a masked palette input whose text is never
// remembered, learned or drafted. It opens only for a built-in and only while the server's plan is the one the row
// showed; Enter stores the value in the keychain, bound to that plan. The extension that declared the action never
// sees it and only learns the outcome from its refreshed view.
func (p *App) askToolServerCredential(h search.Host, extID string, credential api.ToolServerCredential) {
	if !api.IsBuiltInID(extID) {
		h.Toast(toolServerBuiltInOnly)
		return
	}
	host := p.toolServerHost()
	if host == nil {
		h.Toast("MCP servers are not available in this build")
		return
	}
	switch credential.Kind {
	case api.ToolServerCredentialOAuth:
		p.signInToolServer(h, host, credential)
		return
	case api.ToolServerCredentialOAuthClient:
		h.Push(p.toolServerClientIDView(host, credential))
		return
	}
	reference := toolservers.Reference{Kind: toolservers.ReferenceKind(credential.Kind), Name: credential.Name}
	ctx, cancel := context.WithTimeout(context.Background(), toolServerCredentialTimeout)
	defer cancel()
	target, err := host.OpenSecretEntry(ctx, credential.Server, credential.Plan, reference)
	if err != nil {
		h.Toast(err.Error())
		return
	}
	h.Push(p.toolServerCredentialView(host, target))
}

func (p *App) toolServerCredentialView(host *toolservers.Host, target toolservers.SecretTarget) *palette.View {
	label := target.Reference.String() + " of " + target.ServerID
	save := search.Item{
		ID: "tool-server-credential:save", Title: "Save Credential", Subtitle: "Sent only to " + target.Destination,
		Icon: "key-round",
		Actions: []search.Action{{Title: "Save", Dismiss: search.DismissNever, Run: func(h search.Host) {
			p.storeToolServerCredential(h, host, target, h.Query())
		}}},
	}
	return &palette.View{
		Title: "Set Credential", Placeholder: "Value for " + label, Concealed: true,
		Search: func(string) []search.Item { return []search.Item{save} },
	}
}

// storeToolServerCredential writes the value off the UI thread and goes back to the list, which refreshes itself.
func (p *App) storeToolServerCredential(h search.Host, host *toolservers.Host, target toolservers.SecretTarget, value string) {
	if strings.TrimSpace(value) == "" {
		h.Toast("Type the credential first")
		return
	}
	secret := []byte(value)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), toolServerCredentialTimeout)
		defer cancel()
		err := host.StoreSecret(ctx, target, secret)
		clear(secret)
		p.onUI(func() {
			if err != nil {
				h.Toast(err.Error())
				return
			}
			h.Toast("Credential saved")
			h.SetQuery("")
			h.Pop()
		})
	}()
}
