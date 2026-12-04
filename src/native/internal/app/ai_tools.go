package app

import (
	"log"
	"os"
	"path/filepath"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/ext/services"
)

// chatToolset is the tools a conversation may call, over the app's ports and bounded to the home folder. A home folder
// that cannot be read leaves conversations without tools, and the app says so in the log.
func (p *App) chatToolset() chat.Toolset {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Println("chat tools: no home folder, conversations get no tools:", err)
		return chat.Toolset{}
	}
	set, err := tools.Standard(tools.Deps{
		Home:              home,
		FS:                p.ports.FS,
		Shell:             p.ports.Shell,
		Clipboard:         p.ports.Clipboard,
		Host:              p.chatHostOperations(),
		Selection:         p.aiSelection(),
		Screen:            p.aiScreen(),
		ToolServers:       p.chatToolServers(),
		ToolServerManager: p.chatToolServerManager(),
		Canonicalize:      filepath.EvalSymlinks,
		Extra:             p.conversationProgramTools(),
	})
	if err != nil {
		log.Println("chat tools: could not register them:", err)
		return chat.Toolset{}
	}
	return chat.Toolset{Registry: set.Tools, Policy: set.Policy}
}

// chatToolServers is the MCP servers host the chat's MCP tools reach, or nil where this computer cannot run tool
// servers or the host's store cannot open.
func (p *App) chatToolServers() tools.ToolServerHost {
	if p.ports.LocalPrograms == nil || p.ports.ToolServerHTTP == nil {
		return nil
	}
	if host := p.toolServerHost(); host != nil {
		return host
	}
	return nil
}

// chatToolServerManager is the MCP servers host the chat's management tools reach, or nil where the chat's MCP tools
// are unavailable.
func (p *App) chatToolServerManager() tools.ToolServerManager {
	if p.chatToolServers() == nil {
		return nil
	}
	return p.toolServerHost()
}

// chatHostOperations answers the conversation tools' host operations through the same extension services, app index and
// desktop admission an extension's call meets, under the tools' own fixed manifest.
func (p *App) chatHostOperations() tools.HostOperations {
	deps := services.Deps{Clock: p.ports.Clock, Shell: p.ports.Shell, OS: p.goos}
	if p.appsvc != nil {
		deps.Apps = p.appsvc
	}
	return services.New(deps, tools.HostManifest())
}
