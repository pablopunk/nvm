package dictation

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/dictation/cleanup"
)

// toggle starts a dictation when none runs and stops the running one. A key pressed while the microphone is still
// opening, or while the transcript is on its way, does nothing, as 1.x did.
func (e Extension) toggle(ctx api.Context, toAI bool) (api.Result, error) {
	if e.session.isStarting() {
		return api.Result{}, nil
	}
	status, err := ctx.Dictation().Status()
	if err != nil {
		return api.Result{Toast: &api.Toast{Message: err.Error(), Tone: "error"}}, nil
	}
	switch status {
	case api.DictationTranscribing:
		return api.Result{}, nil
	case api.DictationIdle:
		return e.start(ctx, toAI)
	}
	return e.stop(ctx)
}

// start opens the first microphone of the order that works, muting the output while it records. The indicator says so
// while the microphone opens, and names the one it expects once the microphones are listed.
func (e Extension) start(ctx api.Context, toAI bool) (api.Result, error) {
	settings := readSettings(ctx)
	if settings.EngineUnreadable != nil {
		showIndicator(ctx, failureIndicator(settings.EngineUnreadable.Error()))
		return api.Result{}, nil
	}
	optIns := optInsOf(settings, aiAvailable(ctx))
	e.session.beginStart(frontmostAppID(ctx), optIns)
	e.session.setToAI(toAI)
	defer e.session.endStart()
	showIndicator(ctx, waitingIndicator(""))
	if optIns.cleanWithAI {
		prepareCleanup(ctx)
	}
	engine, language := settings.Engine, ""
	if engine == api.DictationEngineDevice {
		if notice := deviceModelNotice(ctx); notice != "" {
			showIndicator(ctx, failureIndicator(notice))
			return api.Result{}, nil
		}
		language = deviceLanguage(settings.Language, deviceModelOrFailure(ctx))
	} else if available, err := ctx.Dictation().APIAvailable(); err != nil || !available {
		showIndicator(ctx, failureIndicator("Sign in to use cloud dictation"))
		return api.Result{}, nil
	}
	deferred := newDeferredIndicator(ctx.Indicators())
	go e.nameMicrophone(ctx, deferred)
	err := ctx.Dictation().Start(api.DictationStartOptions{IndicatorID: IndicatorID, DeviceIDs: microphoneIDs(settings.Microphones),
		MuteSystemAudioWhileRecord: true, Engine: engine, Language: language})
	if err != nil {
		deferred.cancel()
		showFailure(ctx, err)
		return api.Result{}, nil
	}
	deferred.finish()
	e.session.setScreen(screenTermsAsync(ctx, optIns))
	return api.Result{}, nil
}

// showFailure shows why a dictation failed. A failure with no words is a cancellation, which closes the indicator.
func showFailure(ctx api.Context, err error) {
	if message := err.Error(); message != "" {
		showIndicator(ctx, failureIndicator(message))
		return
	}
	hideIndicator(ctx)
}

// stop ends the recording, cleans the transcript when the settings ask, saves it to the history and pastes it into the
// app that had focus when the dictation started. The screen words were read while the user spoke. An opt-in counts
// only when it was on at the start and is still on now: one turned on mid-recording waits for the next.
func (e Extension) stop(ctx api.Context) (api.Result, error) {
	timing := startStopTiming(ctx)
	settings := readSettings(ctx)
	target, started := e.session.takeStart()
	toAI := e.session.takeToAI()
	screen := e.session.takeScreen()
	optIns := started.stillOnIn(optInsOf(settings, aiAvailable(ctx)))
	showIndicator(ctx, transcribingIndicator())
	transcript, err := ctx.Dictation().Stop()
	timing.mark("transcribe")
	if err != nil {
		showFailure(ctx, err)
		return api.Result{}, nil
	}
	if strings.TrimSpace(transcript) == "" {
		showIndicator(ctx, noSpeechIndicator())
		return api.Result{}, nil
	}
	if optIns.cleanWithAI {
		showIndicator(ctx, cleaningIndicator())
	}
	terms := screenTermsIn(screen, optIns)
	timing.mark("screen")
	cleaned := cleanTranscript(ctx, transcript, optIns.cleanWithAI, settings, terms)
	timing.mark("clean")
	text := cleaned.Text
	e.saveTranscript(ctx, text)
	hideIndicator(ctx)
	timing.log(cleaned.Outcome, len(strings.Fields(transcript)))
	if toAI {
		return api.Result{Next: askAIAction(text)}, nil
	}
	return api.Result{Next: pasteAction(text, optIns.keepOnClipboard, target)}, nil
}

// pasteAction pastes the transcript into the app the dictation started in, concealed from clipboard history. Unless keep
// leaves the text on the clipboard, the previous clipboard comes back once the paste has read it.
func pasteAction(text string, keep bool, target string) *api.Action {
	paste := api.PasteText(pasteTitle, text)
	paste.DismissAfterRun = true
	paste.Paste = &api.PasteOptions{
		Concealed:           !keep,
		RestoreClipboard:    !keep,
		ExpectedFrontmostID: target,
	}
	return &paste
}

// frontmostAppID names the app that has the keyboard now. A name the OS cannot give is "", and the paste goes to whatever
// app is in front when it is sent.
func frontmostAppID(ctx api.Context) string {
	app, err := ctx.Desktop().Apps().Frontmost()
	if err != nil {
		return ""
	}
	return app.ID
}

// nameMicrophone shows the microphone a waiting dictation expects, the first connected one of the order, once the
// device list is read. The list also saves the microphones dictation has not seen, for the next dictation.
func (e Extension) nameMicrophone(ctx api.Context, deferred *deferredIndicator) {
	devices, err := ctx.Dictation().Devices()
	if err != nil {
		return
	}
	saved := e.learnMicrophones(ctx, devices)
	if title := deviceTitle(devices, nextMicrophone(saved, devices).ID); title != "" {
		deferred.refine(waitingIndicator(title))
	}
}

// deviceTitle is the title of the microphone deviceID names. "default" and "" name the system default microphone.
func deviceTitle(devices []api.DictationDevice, deviceID string) string {
	for _, device := range devices {
		if device.ID == deviceID || (isDefaultDevice(deviceID) && device.IsDefault) {
			return device.Title
		}
	}
	return ""
}

func isDefaultDevice(deviceID string) bool {
	return deviceID == "" || deviceID == defaultDeviceID
}

// prepareCleanup warms the fast model while the user speaks, so the cleanup at the end waits less.
func prepareCleanup(ctx api.Context) {
	go func() {
		_ = ctx.AI().Prepare(api.AIOptions{Model: api.ModelFast, System: cleanup.System})
	}()
}

// screenTermsAsync reads the words on screen in the background when the opt-ins let the cleanup use them, so the read
// runs while the user speaks instead of after. It returns nil when nothing is read.
func screenTermsAsync(ctx api.Context, optIns privacyOptIns) <-chan []string {
	if !(optIns.cleanWithAI && optIns.screenText) || !ctx.System().HasCapability("ocr") {
		return nil
	}
	terms := make(chan []string, 1)
	go func() { terms <- readScreenTerms(ctx) }()
	return terms
}

// screenTermsIn waits for the words read when the dictation started, and drops them when the screen text opt-in was
// turned off since.
func screenTermsIn(screen <-chan []string, optIns privacyOptIns) []string {
	if screen == nil || !optIns.screenText {
		return nil
	}
	return <-screen
}

// askAIAction opens a chat whose first message is the transcript, with what the user looks at attached: the selection and
// the window of the app they dictated over.
func askAIAction(transcript string) *api.Action {
	return &api.Action{Kind: api.ActionChat, Title: dictateToAITitle, Op: api.ChatNew,
		Chat: &api.ChatAction{Prompt: transcript, Context: &api.ChatContext{Selection: true, Screen: true}}}
}
