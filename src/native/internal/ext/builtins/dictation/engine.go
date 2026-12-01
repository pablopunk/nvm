package dictation

import (
	"fmt"
	"math"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// deviceModelDescription says what choosing the device means, and where its model stands now.
func deviceModelDescription(model api.DictationDeviceModel) string {
	about := "On this device is free, private and works offline, after a one-time " + sizeText(model.SizeBytes) +
		" download. " + model.Credit + "."
	switch model.Status {
	case api.DictationModelReady:
		return "The on-device model is downloaded. " + about
	case api.DictationModelDownloading:
		return fmt.Sprintf("Downloading the on-device model: %d%%. ", percentOf(model.Progress)) + about
	case api.DictationModelFailed:
		return "The last download failed (" + model.Error + "); download it again to resume. " + about
	}
	return about
}

// readEngine is where speech becomes text. An unset engine is the declared default, the cloud, which the host's settings
// service gives. Any value but the two declared engines, JSON null included, or an engine the host cannot read is an
// error and never the cloud, since the user may have chosen to keep their recordings on this device.
func readEngine(store api.Settings) (api.DictationEngine, error) {
	var engine *string
	if err := store.Get(SettingEngine, &engine); err != nil {
		return "", fmt.Errorf("cannot read the Transcription setting, so nothing ran: %w", err)
	}
	if engine == nil {
		return "", fmt.Errorf("the Transcription setting is empty, so nothing ran; choose Cloud or On This Device: %w", api.ErrInvalidInput)
	}
	if !isDeclaredEngine(api.DictationEngine(*engine)) {
		return "", fmt.Errorf("the Transcription setting has no engine %q, so nothing ran; choose Cloud or On This Device: %w", *engine, api.ErrInvalidInput)
	}
	return api.DictationEngine(*engine), nil
}

func isDeclaredEngine(engine api.DictationEngine) bool {
	return engine == api.DictationEngineCloud || engine == api.DictationEngineDevice
}

// deviceModelNotice is what a dictation on the device says when its model is not ready, after starting the download
// when none runs. An empty notice means the model is ready.
func deviceModelNotice(ctx api.Context) string {
	model, err := ctx.Dictation().DeviceModel()
	if err != nil {
		return err.Error()
	}
	switch model.Status {
	case api.DictationModelReady:
		return ""
	case api.DictationModelDownloading:
		return fmt.Sprintf("the on-device model is downloading (%d%%)", percentOf(model.Progress))
	}
	if err := ctx.Dictation().InstallDeviceModel(); err != nil {
		return err.Error()
	}
	return "the on-device model is downloading (" + sizeText(model.SizeBytes) + ")"
}

// startDeviceModelDownload starts the model's download when it is not there yet, and returns the toast that says how
// that went. A download that did not start, or that failed at once, is an error toast with the reason.
func startDeviceModelDownload(ctx api.Context) *api.Toast {
	model, err := ctx.Dictation().DeviceModel()
	if err != nil {
		return errorToast(err.Error())
	}
	switch model.Status {
	case api.DictationModelReady:
		return &api.Toast{Message: "The on-device model is downloaded"}
	case api.DictationModelDownloading:
		return &api.Toast{Message: fmt.Sprintf("The on-device model is downloading (%d%%)", percentOf(model.Progress))}
	}
	if err := ctx.Dictation().InstallDeviceModel(); err != nil {
		return errorToast(err.Error())
	}
	return downloadStartedToast(ctx, model.SizeBytes)
}

// downloadStartedToast says the download runs, after reading the model's state again: a download that failed at once,
// or never started, says so.
func downloadStartedToast(ctx api.Context, size int64) *api.Toast {
	model, err := ctx.Dictation().DeviceModel()
	switch {
	case err != nil:
		return errorToast(err.Error())
	case model.Status == api.DictationModelFailed:
		return errorToast("The download failed: " + model.Error)
	case model.Status == api.DictationModelReady:
		return &api.Toast{Message: "The on-device model is downloaded"}
	case model.Status != api.DictationModelDownloading:
		return errorToast("The download did not start. Try again.")
	}
	return &api.Toast{Message: "Downloading the on-device model (" + sizeText(size) + ")"}
}

func errorToast(message string) *api.Toast {
	return &api.Toast{Message: message, Tone: "error"}
}

func percentOf(progress float64) int {
	return int(math.Floor(min(1, max(0, progress)) * 100))
}

// sizeText is a download size in whole megabytes.
func sizeText(bytes int64) string {
	return fmt.Sprintf("%d MB", int(math.Round(float64(bytes)/1e6)))
}
