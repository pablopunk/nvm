package app

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

// programResidentLimit bounds a conversation program's child on every OS. A program holds a few notes, so the limit is
// far below an extension's. Like extension children, the child gets no address-space cap: it is this whole app
// binary, whose runtime and libraries reserve nearly all of a 2 GiB cap, so that cap killed it on Linux before the
// program ran.
const (
	programResidentLimit = 512 << 20
	programStartTimeout  = 10 * time.Second
)

// conversationProgramTools is run_program, the one tool through which a conversation reads and changes Nevermind's own
// data, and the capability index that says what run_program reaches. It runs the model's program in a throwaway child of the extension runtime, over the notes the notes extension
// shows, the user's global shortcuts and aliases, the background jobs, every extension's settings, the clipboard history, the AI tools extensions declare, file changes in the home folder, and the apps and windows the desktop services control. Builder chats do not get it: they keep their own tools. Without an executable to start the child from, the
// conversation simply goes without it.
func (p *App) conversationProgramTools() []agent.Tool {
	exe, err := os.Executable()
	if err != nil {
		log.Println("chat tools: no executable, conversations get no programs:", err)
		return nil
	}
	ports := p.ports
	opts := codemode.Options{
		Supervisor: supervisor.Config{
			Worker:        real.NewWorker(),
			Clock:         ports.Clock,
			Processes:     ports.Processes,
			Executable:    exe,
			ResidentLimit: programResidentLimit,
			StartTimeout:  programStartTimeout,
			Log:           logx.Default(),
		},
		Files:           ports.FS,
		StageRoot:       filepath.Join(dataDir(), "programs"),
		Notes:           p.extensionNotes,
		Shortcuts:       p.extensionShortcuts(),
		ShortcutEditor:  p.extensionShortcutEditor(),
		AliasEditor:     p.extensionAliasEditor(),
		Jobs:            jobsSurface{p: p},
		Extensions:      p.extensionsEditor(),
		Preferences:     p.extensionPreferenceEditor(),
		Tools:           p.extensionAITools(),
		History:         p.extensionHistory,
		Clipboard:       ports.Clipboard,
		ClipboardImages: p.extensionClipboardImages(),
		Palette:         p.paletteHost(),
		Home:            programHome(),
		Shell:           ports.Shell,
		Canonicalize:    filepath.EvalSymlinks,
	}
	p.addProgramDesktop(&opts)
	runner := codemode.NewRunner(opts)
	offers := p.conversationOffers()
	p.conversationPrompt = codemode.ConversationSystemPrompt(chat.ConversationSystemPrompt, offers)
	return []agent.Tool{codemode.Tool(runner), codemode.CapabilitiesTool(offers)}
}

// conversationSystemPrompt is the conversation's instruction: with what programs reach once they are offered.
func (p *App) conversationSystemPrompt() string {
	if p.conversationPrompt == "" {
		return chat.ConversationSystemPrompt
	}
	return p.conversationPrompt
}

// programHome is the home folder file changes stay in, or "" when it cannot be read, which leaves them unavailable.
func programHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Println("chat tools: no home folder, programs change no files:", err)
		return ""
	}
	return home
}

// addProgramDesktop gives programs the apps and windows the desktop services control. The app lifecycle is read at each
// run, not here: the chats register their tools before the app services start.
func (p *App) addProgramDesktop(opts *codemode.Options) {
	opts.Apps = p.programApps
	opts.Windows = p.extensionWindows()
	opts.Desktops = p.ports.Desktops
	opts.Frontmost = p.ports.Windows
	opts.Capabilities = p.ports.Capabilities
	opts.OS = p.goos
}

// programApps is the app lifecycle the conversation's programs reach, the one extensions reach, or nil before it exists.
func (p *App) programApps() services.AppLifecycle {
	if p.appsvc == nil {
		return nil
	}
	return p.appsvc
}
