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

// askToolServerCredential is the host-owned secret-entry action: a masked palette input whose text is never
// remembered, learned or drafted. Enter stores the value in the keychain, bound to the plan the prompt was opened
// for; the extension that declared the action never sees it and only learns the outcome from its refreshed view.
func (p *App) askToolServerCredential(h search.Host, _ string, credential api.ToolServerCredential) {
	host := p.toolServerHost()
	if host == nil {
		h.Toast("MCP servers are not available in this build")
		return
	}
	reference := toolservers.Reference{Kind: toolservers.ReferenceKind(credential.Kind), Name: credential.Name}
	ctx, cancel := context.WithTimeout(context.Background(), toolServerCredentialTimeout)
	defer cancel()
	target, err := host.OpenSecretEntry(ctx, credential.Server, reference)
	if err != nil {
		h.Toast(err.Error())
		return
	}
	h.Push(p.toolServerCredentialView(host, target))
}

func (p *App) toolServerCredentialView(host *toolservers.Host, target toolservers.SecretTarget) *palette.View {
	label := target.Reference.String() + " of " + target.ServerID
	save := search.Item{
		ID: "tool-server-credential:save", Title: "Save Credential", Subtitle: "Stored in the keychain for " + label,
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
