package app

import (
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/jobs/hostjobs"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/store"
)

// toolServerRuntime is the one MCP servers host of the app, built once.
type toolServerRuntime struct {
	once sync.Once
	host atomic.Pointer[toolservers.Host]
}

// toolServerOwnedPaths are mcp.json and the folder of the MCP servers' records. Extension file operations may not change
// them: mcp.json is changed through MCP Servers, and the records decide what may run.
func toolServerOwnedPaths() []string {
	return []string{filepath.Join(sharedDir(), toolservers.ConfigFileName), toolServerStoreDir()}
}

func toolServerStoreDir() string {
	return filepath.Join(dataDir(), "tool-servers")
}

// toolServerHost returns the MCP servers host: mcp.json in the shared folder, its records in the machine-local store,
// programs and remote servers through the tool server ports. It is nil when its store cannot open; the "MCP Servers"
// built-in then reports the service unavailable. Quitting retires every running server.
func (p *App) toolServerHost() *toolservers.Host {
	p.toolServers.once.Do(func() {
		st, err := store.Open(p.ports.FS, p.ports.Clock, toolServerStoreDir())
		if err != nil {
			log.Println("tool servers: store unavailable:", err)
			return
		}
		host := toolservers.NewHost(toolservers.HostDeps{
			File:     toolservers.OpenConfigFile(p.ports.FS, filepath.Join(sharedDir(), toolservers.ConfigFileName)),
			Programs: p.ports.LocalPrograms, HTTP: p.ports.ToolServerHTTP, Keychain: p.ports.Keychain,
			Ledger: toolservers.OpenStoreLedger(st, p.ports.FS), Clock: p.ports.Clock, Asker: tools.ToolServerAsker{},
			Browser: real.SignInBrowser(p.ports.Shell), PlaintextLoopbackSignIn: real.PlaintextLoopbackSignIn,
		})
		mygo.App.OnQuit(func() {
			host.RetireAll()
			_ = st.Close()
		})
		p.toolServers.host.Store(host)
	})
	return p.toolServers.host.Load()
}

// toolServersPort is what the toolServers service of the built-in "MCP Servers" reaches: the host and the server lists
// of other apps on this machine.
func (p *App) toolServersPort() *services.ToolServersPort {
	host := p.toolServerHost()
	if host == nil || p.ports.LocalPrograms == nil || p.ports.ToolServerHTTP == nil {
		return nil
	}
	userConfig, _ := os.UserConfigDir()
	return &services.ToolServersPort{Host: host, Locations: toolservers.ImportLocations(userHomeDir(), userConfig)}
}

// registerToolServerIdleSweep stops MCP servers that have been idle, on the background scheduler. Before the host is
// built nothing runs, so there is nothing to stop.
func (p *App) registerToolServerIdleSweep() {
	p.registerHostJob(hostjobs.ToolServerIdleSweep(p.stopIdleToolServers))
}

func (p *App) stopIdleToolServers() int {
	if host := p.toolServers.host.Load(); host != nil {
		return host.StopIdleServers()
	}
	return 0
}

// trashUnlessHostOwned is the declarative Trash action of extensions: it refuses mcp.json, the MCP servers' records and
// the folders that hold them, as the extension file service does.
func (p *App) trashUnlessHostOwned(path string) error {
	if err := services.RefuseHostOwnedPath(p.ports.FS, p.goos, toolServerOwnedPaths(), path); err != nil {
		return err
	}
	return p.ports.Shell.Trash(path)
}
