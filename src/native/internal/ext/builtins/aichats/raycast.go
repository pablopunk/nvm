package aichats

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/builder"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Refs of Port Raycast Extension. The typed name or URL travels under argSource.
const (
	CommandPortRaycast = "port-raycast-extension"
	opRaycastRows      = "raycast-rows"
	opPortRaycast      = "port-raycast"
	argSource          = "source"
	portRaycastTitle   = "Port Raycast Extension"
)

// portRaycastCommand asks for a Raycast extension in the palette's own input.
func portRaycastCommand() api.Command {
	return api.Command{
		ID: CommandPortRaycast, Title: portRaycastTitle, Subtitle: "Rewrite a Raycast extension as a Nevermind extension",
		Icon: "download", Section: search.KindCommands,
		Keywords: strings.Fields("raycast port convert import extension store"),
	}
}

// portRaycastView takes a name or URL as the query; its one row starts the builder chat that ports it.
func portRaycastView() *api.View {
	return &api.View{
		Kind: api.ViewList, Title: portRaycastTitle, Placeholder: "Raycast extension name or URL",
		Search: &api.ActionRef{ID: opRaycastRows},
	}
}

// raycastRows answers the typed text with the row that ports it, or with why it names no Raycast extension.
func raycastRows(text string) []api.Item {
	source := strings.TrimSpace(text)
	if source == "" {
		return []api.Item{}
	}
	ref, err := builder.ResolveRaycastRef(source)
	if err != nil {
		return []api.Item{{ID: "unresolved", Title: "Not a Raycast extension", Subtitle: err.Error(), Icon: "circle-alert"}}
	}
	port := api.Run(opPortRaycast, "Port", map[string]string{argSource: source})
	return []api.Item{{
		ID: "port", Title: "Port " + ref.Name, Subtitle: "Fetch it from raycast/extensions and rewrite it with AI", Icon: "download",
		Appearance: &api.Appearance{Foreground: "purple"}, Primary: &port, Actions: []api.Action{port},
	}}
}

// startRaycastPort opens a builder chat whose first message, the user's own turn, asks to port source.
func startRaycastPort(ctx api.Context, source string) (api.Result, error) {
	ref, err := builder.ResolveRaycastRef(source)
	if err != nil {
		return api.Result{}, err
	}
	return next(ctx.AIBuilder().StartChat(builder.PortRaycastPrompt(source), "Port "+ref.Name)), nil
}
