package dictation

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/pablopunk/nvm/native/internal/dictation/audiomute"
	"github.com/pablopunk/nvm/native/internal/dictation/devicemodel"
	"github.com/pablopunk/nvm/native/internal/dictation/recordings"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Account is the part of the account a dictation needs: whether hosted transcription is available, the backend port,
// and the note a refusal leaves for the account view.
type Account interface {
	SignedIn() bool
	Transcriber() Transcriber
	NoteError(err error)
}

// EngineConfig holds the ports an Engine runs on. Recordings keeps the audio of unfinished dictations; nil keeps none.
// Muter silences the output while a dictation records; nil leaves the output alone. Background and Warn are as in Config.
type EngineConfig struct {
	Microphone platform.Microphone
	Codec      platform.OpusCodec
	Account    Account
	Recordings *recordings.Store
	// Recent keeps the audio of the last few transcribed dictations, for replaying one whose text came out wrong; nil
	// deletes the audio once the text is in.
	Recent *recordings.Store
	Retry  RetryPolicy
	Muter  *audiomute.Muter
	// Clock times each capture against its audio; nil skips that check.
	Clock platform.Clock
	// Speech and Model run dictations on the device; nil leaves only the cloud.
	Speech     platform.SpeechRecognizer
	Model      *devicemodel.Manager
	OnLevel    func(level float64, current func() bool)
	Background func(name string, fn func())
	Warn       func(event string, fields map[string]any)
}

// Engine is the host's dictation for the extensions: the one dictation the service runs, the output mute around it,
// and the saved recordings. Audio stays in the host; the caller sees transcripts and the failure words the user reads.
type Engine struct {
	cfg     EngineConfig
	service *Service
	device  *DeviceTranscriber
	muteMu  sync.Mutex
	muteCtx context.Context
	lease   *audiomute.Lease
}

// NewEngine returns an idle engine over cfg.
func NewEngine(cfg EngineConfig) *Engine {
	engine := &Engine{cfg: cfg}
	serviceConfig := Config{
		Microphone: cfg.Microphone,
		Codec:      cfg.Codec,
		OnLevel:    cfg.OnLevel,
		Background: cfg.Background,
		Warn:       cfg.Warn,
		Retry:      cfg.Retry,
		Clock:      cfg.Clock,
	}
	if cfg.Account != nil {
		serviceConfig.Transcriber = cfg.Account.Transcriber()
	}
	if cfg.Recordings != nil {
		serviceConfig.Recorder = cfg.Recordings
		if cfg.Recent != nil {
			serviceConfig.Recorder = recentKeeper{Store: cfg.Recordings, recent: cfg.Recent}
		}
	}
	engine.service = NewService(serviceConfig)
	if cfg.Speech != nil && cfg.Model != nil {
		engine.device = NewDeviceTranscriber(cfg.Speech, cfg.Codec, cfg.Model)
	}
	return engine
}

// RecoverMute gives the output back its state when the last run stopped in the middle of a dictation.
func (e *Engine) RecoverMute() error {
	if e.cfg.Muter == nil {
		return nil
	}
	return e.cfg.Muter.RecoverAfterCrash()
}

// Status maps the service's phase onto the extension API's status.
func (e *Engine) Status() api.DictationStatus {
	switch e.service.Snapshot().Phase {
	case PhaseRecording:
		return api.DictationRecording
	case PhaseTranscribing:
		return api.DictationTranscribing
	}
	return api.DictationIdle
}

// APIAvailable reports whether the account can send audio for hosted transcription.
func (e *Engine) APIAvailable() bool {
	return e.cfg.Account != nil && e.cfg.Account.SignedIn()
}

// Devices lists the microphones, the default one marked. A list that cannot be read is an empty one.
func (e *Engine) Devices() ([]api.DictationDevice, error) {
	devices, err := e.cfg.Microphone.Devices()
	if err != nil {
		return nil, userFailure(err)
	}
	out := make([]api.DictationDevice, 0, len(devices))
	for _, device := range devices {
		out = append(out, api.DictationDevice{ID: device.ID, Title: device.Title, IsDefault: device.Default})
	}
	return out, nil
}

// Start opens the microphone. When requested, output is muted once capture is ready.
func (e *Engine) Start(options api.DictationStartOptions) error {
	return e.StartWithLevel(options, nil)
}

// StartWithLevel keeps the meter bound to the recording admitted by this start.
func (e *Engine) StartWithLevel(options api.DictationStartOptions, sink func(float64, string, func() bool)) error {
	transcriber, err := e.transcriberFor(options.Engine)
	if err == nil && options.Engine == api.DictationEngineDevice {
		err = e.useDeviceLanguage(options.Language)
	}
	if err != nil {
		return e.failure("start", err)
	}
	var afterReady, afterCapture func(context.Context)
	if options.MuteSystemAudioWhileRecord && e.cfg.Muter != nil {
		afterReady, afterCapture = e.muteWhenReady, e.restoreMute
	}
	if err := e.service.startOn(transcriber, microphoneOrderOf(options), sink, afterReady, afterCapture); err != nil {
		return e.failure("start", err)
	}
	return nil
}

// Stop ends the recording, gives the output back and returns the transcript.
func (e *Engine) Stop() (string, error) {
	text, err := e.service.Stop()
	if err != nil {
		return "", e.failure("stop", err)
	}
	return text, nil
}

// Cancel drops the dictation in progress and gives the output back.
func (e *Engine) Cancel() error {
	e.service.Cancel()
	return nil
}

// Recordings lists the saved dictations, newest first. The dictation in progress is on disk too, but it is not listed
// until it ends without a transcript.
func (e *Engine) Recordings() ([]api.SavedDictation, error) {
	if e.cfg.Recordings == nil {
		return nil, nil
	}
	saved, err := e.cfg.Recordings.List()
	if err != nil {
		return nil, userFailure(err)
	}
	active := e.service.ActiveRecordingID()
	out := make([]api.SavedDictation, 0, len(saved))
	for _, recording := range saved {
		if recording.ID == active {
			continue
		}
		out = append(out, api.SavedDictation{ID: recording.ID, CreatedAtMs: recording.CreatedAt, SegmentCount: recording.SegmentCount, Failure: recording.Failure})
	}
	return out, nil
}

// Retry transcribes a saved dictation again in the cloud. The recording stays until the caller deletes it.
func (e *Engine) Retry(ctx context.Context, id string) (string, error) {
	return e.RetryOn(ctx, id, api.DictationEngineCloud)
}

// RetryOn transcribes a saved dictation again on engine. The recording stays until the caller deletes it.
func (e *Engine) RetryOn(ctx context.Context, id string, engine api.DictationEngine) (string, error) {
	transcriber, err := e.transcriberFor(engine)
	if err != nil {
		return "", e.failure("retry", err)
	}
	text, err := e.service.RetryOn(ctx, id, transcriber)
	if err != nil {
		return "", e.failure("retry", err)
	}
	return text, nil
}

// DeleteRecording drops a saved dictation's audio.
func (e *Engine) DeleteRecording(id string) error {
	if e.cfg.Recordings == nil {
		return api.ErrNotFound
	}
	if err := e.cfg.Recordings.Remove(id); err != nil {
		return userFailure(err)
	}
	return nil
}

// muteWhenReady lets capture begin before touching audio output. Start waits for the mute attempt before showing
// Listening, while capture continues to retain input and Stop or Cancel can still close the microphone.
func (e *Engine) muteWhenReady(ctx context.Context) {
	done := make(chan struct{})
	e.service.cfg.Background("dictation.mute", func() {
		defer close(done)
		e.beginMute(ctx)
	})
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (e *Engine) beginMute(ctx context.Context) {
	e.muteMu.Lock()
	defer e.muteMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	// A cancelled capture may still be on its way to restore. Restore its lease before muting for this one.
	e.restoreMuteLocked()
	lease, err := e.cfg.Muter.Begin()
	if err != nil {
		e.warn("dictation.mute-failed", err)
		return
	}
	e.muteCtx, e.lease = ctx, lease
}

func (e *Engine) restoreMute(ctx context.Context) {
	e.muteMu.Lock()
	defer e.muteMu.Unlock()
	if e.muteCtx == ctx {
		e.restoreMuteLocked()
	}
}

func (e *Engine) restoreMuteLocked() {
	lease := e.lease
	e.muteCtx, e.lease = nil, nil
	if err := lease.Restore(); err != nil {
		e.warn("dictation.unmute-failed", err)
	}
}

func (e *Engine) warn(event string, err error) {
	if e.cfg.Warn != nil {
		e.cfg.Warn(event, map[string]any{"error": err.Error()})
	}
}

// failure logs a dictation failure with its raw error, so the log names the call that failed, and returns the words the
// user reads. A cancellation is not a failure and is not logged.
func (e *Engine) failure(stage string, err error) error {
	if e.cfg.Warn != nil && !errors.Is(err, ErrCancelled) {
		e.cfg.Warn("dictation.failed", map[string]any{"stage": stage, "error": err.Error(), "message": FailureMessage(err)})
	}
	return userFailure(err)
}

// microphoneOrderOf is the microphones a start asks for by priority: its DeviceIDs, else its one DeviceID.
func microphoneOrderOf(options api.DictationStartOptions) []string {
	if len(options.DeviceIDs) > 0 {
		return options.DeviceIDs
	}
	return []string{options.DeviceID}
}

// microphoneID maps the extension API's default-device spellings onto the platform's: "" and "default" are the
// system default microphone.
func microphoneID(id string) string {
	if id == "default" {
		return ""
	}
	return id
}

// userError carries the words the user reads as its message, and the API cause that classifies it for extensions.
// A cancelled dictation has an empty message: the caller closes its indicator without saying anything.
type userError struct {
	message string
	cause   error
}

func (e userError) Error() string { return e.message }

func (e userError) Unwrap() error { return e.cause }

// userFailure turns a dictation error into the user's words and the API cause. Cancellation has no words.
func userFailure(err error) error {
	message := FailureMessage(err)
	return userError{message: message, cause: apiCauseOf(err)}
}

func apiCauseOf(err error) error {
	switch {
	case errors.Is(err, ErrCancelled):
		return api.ErrNotAvailable
	case errors.Is(err, platform.ErrDenied):
		return api.ErrPermission
	case errors.Is(err, platform.ErrNotFound):
		return api.ErrNotFound
	case errors.Is(err, ErrUnsupportedLanguage):
		return api.ErrInvalidInput
	}
	return api.ErrNotAvailable
}

// transcriberFor returns where a dictation on engine goes: the cloud's transcriber, or the device's once its model is
// downloaded.
func (e *Engine) transcriberFor(engine api.DictationEngine) (Transcriber, error) {
	switch engine {
	case "", api.DictationEngineCloud:
		return e.service.cfg.Transcriber, nil
	case api.DictationEngineDevice:
		if e.device == nil {
			return nil, fmt.Errorf("%w: %w", ErrDeviceUnavailable, platform.ErrUnsupported)
		}
		if !e.cfg.Model.Ready() {
			return nil, fmt.Errorf("%w: %w", ErrDeviceUnavailable, devicemodel.ErrNotReady)
		}
		return e.device, nil
	}
	return nil, fmt.Errorf("%w: dictation has no engine %q", api.ErrInvalidInput, engine)
}

// useDeviceLanguage makes the device read speech in language from now on, retries included. An empty language detects
// it; a language the model does not list is refused.
func (e *Engine) useDeviceLanguage(language string) error {
	if language != "" && !e.cfg.Model.Manifest().HasLanguage(language) {
		return fmt.Errorf("%w: %q", ErrUnsupportedLanguage, language)
	}
	e.device.UseLanguage(language)
	return nil
}

// DeviceModel describes the on-device model and its download.
func (e *Engine) DeviceModel() api.DictationDeviceModel {
	if e.cfg.Model == nil {
		return api.DictationDeviceModel{Status: api.DictationModelMissing, Error: "On-device dictation is not available in this build."}
	}
	manifest, state := e.cfg.Model.Manifest(), e.cfg.Model.State()
	return api.DictationDeviceModel{
		Title: manifest.Title, Credit: manifest.Credit, SizeBytes: state.Size,
		Status: string(state.Status), Progress: state.Progress, Error: state.Error, Languages: dictationLanguages(manifest.Languages),
	}
}

func dictationLanguages(languages []devicemodel.Language) []api.DictationLanguage {
	out := make([]api.DictationLanguage, 0, len(languages))
	for _, language := range languages {
		out = append(out, api.DictationLanguage{Code: language.Code, Title: language.Title})
	}
	return out
}

// InstallDeviceModel starts the model's download in the background. A build without the model has nothing to download,
// which is an error the caller shows.
func (e *Engine) InstallDeviceModel() error {
	if e.cfg.Model == nil {
		return fmt.Errorf("on-device dictation is not available in this build: %w", api.ErrNotAvailable)
	}
	background := e.cfg.Background
	if background == nil {
		background = supervisedBackground
	}
	e.cfg.Model.Install(background)
	return nil
}
