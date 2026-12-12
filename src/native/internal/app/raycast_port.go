package app

import (
	"context"
	"errors"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/builder"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/search"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// portRaycastTitle names the command that starts a builder chat porting a Raycast extension.
const portRaycastTitle = "Port Raycast Extension"

// portRaycastCommand is the palette command that asks for a Raycast extension in the palette's own input.
func (p *App) portRaycastCommand() command {
	return command{ID: shortcuts.CommandPortRaycast, Title: portRaycastTitle, Keywords: "raycast port convert import extension store", Icon: "download", Subtitle: "Rewrite a Raycast extension as a Nevermind extension",
		Run: func(h search.Host) { h.Push(p.portRaycastView()) }}
}

// portRaycastView takes a name or URL as the query. Its one row starts the builder chat that ports it; the chat's first
// message is the typed text, so it is the user's own turn.
func (p *App) portRaycastView() *palette.View {
	return &palette.View{Title: portRaycastTitle, Placeholder: "Raycast extension name or URL", Search: func(q string) []search.Item {
		source := strings.TrimSpace(q)
		if source == "" {
			return nil
		}
		ref, err := builder.ResolveRaycastRef(source)
		if err != nil {
			return []search.Item{{Title: "Not a Raycast extension", Subtitle: err.Error(), Icon: "circle-alert", Tone: "gray"}}
		}
		return []search.Item{{Title: "Port " + ref.Name, Subtitle: "Fetch it from raycast/extensions and rewrite it with AI", Icon: "download", Tone: "purple", Prominent: true,
			Actions: []search.Action{{Title: "Port", Run: func(h search.Host) {
				h.Push(p.startedChatViewWithDraft("builder", builder.PortRaycastPrompt(source), "", "", true))
			}}}}}
	}}
}

// raycastGetter reads public GitHub URLs through the public-address HTTP port, so it can reach no private address.
func (p *App) raycastGetter() builder.HTTPGetter {
	return func(ctx context.Context, url string, limit int64) (int, []byte, error) {
		if p.ports.PublicHTTP == nil {
			return 0, nil, errors.New("no public web access")
		}
		return platform.Fetch(ctx, p.ports.PublicHTTP, url, limit)
	}
}
