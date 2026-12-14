// Package dictation is the built-in that records speech and pastes the transcript where the user is typing. Dictate
// starts a dictation and stops it, the indicator shows each state, the transcript is cleaned with the fast model when
// the settings ask, and Dictation History keeps the transcripts and the dictations whose transcription failed.
//
// Layer: ext. The package imports api, search, its cleanup and history subpackages and the standard library.
package dictation

import (
	"fmt"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/dictation/history"
	"github.com/pablopunk/nvm/native/internal/search"
)

// ID is the built-in's identity. It is the 1.x dictation extension id, so the shortcuts of its rows keep their 1.x keys.
const ID = "nevermind.dictation"

// Row ids and the shortcut actions 1.x stored their keys under. The shortcut actions are the rows' CustomizeAs: the
// host maps "command:dictate" and "command:dictation-history" to the 1.x keys, so the shortcuts keep working as in 1.x.
const (
	DictateCommandID     = "dictate"
	DictateToAICommandID = "dictate-to-ai"
	HistoryCommandID     = "dictation-history"
	dictateTitle         = "Dictate"
	historyTitle         = "Dictation History"
	dictateSubtitle      = "Start or stop cloud voice dictation"
	dictateToAITitle     = "Dictate to AI"
	dictateToAISubtitle  = "Speak a question, then ask AI about what you are looking at"
	historySubtitle      = "Browse and copy previous dictations"
	settingsTitle        = "Dictation Settings"
	scoreRootCommand     = 12
	pasteTitle           = "Paste Dictation"
	copyTranscriptTitle  = "Copy Transcript"
)

// Refs of the actions the views and the forms run. The args carry the saved dictation or transcript id.
const (
	RefOpenSettings     = "open-settings"
	refRetry            = "retry-recording"
	refRetryOnCloud     = "retry-recording-on-cloud"
	retryOnCloudTitle   = "Retry with Cloud"
	refDeleteRecording  = "delete-recording"
	refDeleteTranscript = "delete-transcript"
	refClearHistory     = "clear-history"
	argID               = "id"
)

// Extension is the dictation built-in. Its session holds what one dictation needs while it runs, and legacy holds the
// transcripts the app kept before this built-in; they answer until the first save.
type Extension struct {
	legacy  Legacy
	session *session
}

// Legacy is the dictation history the app held in its own document before this built-in.
type Legacy struct {
	History []history.Entry
}

// session is the state of the dictation in progress: the app it pastes into and the opt-ins it started with. Actions
// run on their own goroutines, so it is guarded.
type session struct {
	mu          sync.Mutex
	starting    bool
	toAI        bool
	target      string
	optIns      privacyOptIns
	screen      <-chan []string
	microphones microphoneList
	// orderMu serializes the changes of the microphones setting, so a microphone learned while the user reorders them
	// is not lost.
	orderMu sync.Mutex
}

// New returns the dictation built-in with the legacy state it reads until it saves its own.
func New(legacy Legacy) Extension {
	return Extension{legacy: legacy, session: &session{}}
}

// Manifest identifies the built-in, declares the capabilities its calls need, as a folder extension would, and declares
// its settings, so the host keeps them and the built-in AI can read and change them.
func (Extension) Manifest() api.Manifest {
	return api.Manifest{
		APIVersion: "1.0",
		Identity:   api.Identity{ID: ID, Title: "Dictation"},
		Capabilities: []api.Capability{
			api.CapabilityDictation, api.CapabilityAI, api.CapabilityOCR, api.CapabilityDesktopApps,
			api.CapabilityDesktopClipboard, api.CapabilityDesktopKeyboard, api.CapabilitySettingsWrite,
		},
		Settings:  settingDefinitions(),
		Publishes: []string{SettingDevice},
	}
}

// Commands lists Dictate and Dictation History at the root. Their shortcuts are keyed by the command ids, which the host
// maps to the 1.x keys, so the shortcuts a user set in 1.x keep working. Loading them saves the microphones dictation
// has not seen and publishes the next one's title for the Settings page's Dictation row; when the host cannot list
// them, the first of the order, which it then tries first.
func (e Extension) Commands(ctx api.Context) ([]api.Command, error) {
	devices, err := ctx.Dictation().Devices()
	if err != nil {
		_ = ctx.Settings().PublishDisplay(SettingDevice, readSettings(ctx).Microphones[0].Title)
	} else {
		publishNextMicrophone(ctx, e.learnMicrophones(ctx, devices), devices)
	}
	commands := []api.Command{dictateCommand(), historyCommand()}
	if aiAvailable(ctx) {
		commands = append(commands, dictateToAICommand())
	}
	return commands, nil
}

// dictateCommand starts or stops a dictation in the background. Its menu opens the settings.
func dictateCommand() api.Command {
	return api.Command{
		ID: DictateCommandID, Title: dictateTitle, Subtitle: dictateSubtitle, Icon: "mic", Score: scoreRootCommand,
		Aliases: []string{"dictate", "dictation", "voice dictation"}, Keywords: []string{"dictate dictation voice speech transcribe"},
		Mode: api.ModeBackground, DismissAfterRun: true, Appearance: &api.Appearance{Foreground: api.ColorNone},
		Section: search.KindCommands, LearnKey: "cmd:" + dictateTitle,
		ActionPanel: api.Panel(api.Section("", api.Run(RefOpenSettings, "Settings", nil))),
	}
}

// dictateToAICommand records like Dictate and, when stopped, opens a chat with the transcript as its first message and
// the selection and window it dictated over attached. Either command stops the recording the other started.
func dictateToAICommand() api.Command {
	return api.Command{
		ID: DictateToAICommandID, Title: dictateToAITitle, Subtitle: dictateToAISubtitle, Icon: "mic", Score: scoreRootCommand,
		Aliases: []string{"dictate to ai", "ask ai by voice", "voice question"}, Keywords: []string{"dictate voice ask ai question speech context"},
		Mode: api.ModeBackground, DismissAfterRun: true, Appearance: &api.Appearance{Foreground: api.ColorNone},
		Section: search.KindCommands, LearnKey: "cmd:" + dictateToAITitle, Placement: []api.Placement{api.PlacementSearch},
	}
}

// historyCommand opens the list of transcripts and saved dictations.
func historyCommand() api.Command {
	return api.Command{
		ID: HistoryCommandID, Title: historyTitle, Subtitle: historySubtitle, Icon: "history", Score: scoreRootCommand,
		Aliases: []string{"dictation history", "transcripts", "voice history"}, Keywords: []string{"dictation history transcripts voice history"},
		Appearance: &api.Appearance{Foreground: api.ColorNone}, Section: search.KindCommands, LearnKey: "cmd:" + historyTitle,
	}
}

// RunAction runs the rows' actions and the views' actions.
func (e Extension) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	args := in.Ref.Args
	switch in.Ref.ID {
	case DictateCommandID:
		return e.toggle(ctx, false)
	case DictateToAICommandID:
		return e.toggle(ctx, true)
	case HistoryCommandID:
		return e.openHistory(ctx)
	case RefOpenSettings:
		return e.openSettings(ctx)
	case refEditDictionary:
		return editDictionary(ctx)
	case refSaveDictionary:
		return saveDictionary(ctx, in.EditorContent)
	case refInstallModel:
		return e.installDeviceModel(ctx)
	case refRefreshSettings:
		return e.refreshSettings(ctx)
	case refListMicrophones:
		return e.listMicrophones(ctx)
	case refOpenMicrophones:
		return e.openMicrophones(ctx)
	case refListMicrophoneOrder:
		return e.listMicrophoneOrder(ctx)
	case refReorderMicrophones:
		return e.reorderMicrophones(ctx, in.ItemIDs)
	case refForgetMicrophone:
		return e.forgetMicrophone(ctx, args[argID])
	case refRetry:
		return e.retry(ctx, args[argID])
	case refRetryOnCloud:
		return e.retryOn(ctx, args[argID], api.DictationEngineCloud)
	case refDeleteRecording:
		return e.deleteRecording(ctx, args[argID])
	case refDeleteTranscript:
		return e.deleteTranscript(ctx, args[argID])
	case refClearHistory:
		return e.clearHistory(ctx)
	}
	return api.Result{}, fmt.Errorf("the dictation built-in has no action %q: %w", in.Ref.ID, api.ErrInvalidInput)
}

// pushView opens view above the current page.
func pushView(ctx api.Context, view api.View) api.Result {
	return ctx.Navigation().Push(&view)
}

// replaceView shows view in place of the current page.
func replaceView(ctx api.Context, view api.View) api.Result {
	return ctx.Navigation().Replace(&view)
}
