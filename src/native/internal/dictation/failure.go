package dictation

import (
	"errors"

	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/backend/auth"
	"github.com/pablopunk/nvm/native/internal/dictation/devicemodel"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// SavedRecordingNotice follows a failure whose recording was kept, so the user knows where to retry it.
const SavedRecordingNotice = "Your recording was saved. Open Dictation History to retry."

// cancelledRecordingNote is the reason the history shows for a dictation the user cancelled after speaking.
const cancelledRecordingNote = "Cancelled before it was transcribed."

// FailureMessage says what went wrong in a dictation, in words the user can act on. It is the single copy source
// for dictation failures, so the indicator, the toast and the account notice agree.
func FailureMessage(err error) string {
	var saved *SavedError
	if errors.As(err, &saved) {
		return FailureMessage(saved.Err) + " " + SavedRecordingNotice
	}
	if errors.Is(err, ErrCancelled) {
		return ""
	}
	if errors.Is(err, ErrBusy) {
		return "Dictation is already running."
	}
	if errors.Is(err, ErrCodec) {
		return "Dictation needs the Opus codec library (libopus), which is not installed on this system."
	}
	if notice, ok := auth.SpendCapNoticeFromError(err); ok {
		return notice.Message
	}
	if errors.Is(err, ErrNotReady) {
		return "The microphone did not start picking up sound. Check that it is connected, then try again."
	}
	if errors.Is(err, devicemodel.ErrNotReady) {
		return "Download the on-device model in Dictation Settings first."
	}
	if errors.Is(err, ErrUnsupportedLanguage) {
		return "The on-device model does not transcribe the chosen language. Choose another in Dictation Settings."
	}
	if errors.Is(err, ErrDeviceUnavailable) {
		return "On-device dictation is not available in this build. Choose Cloud in Dictation Settings."
	}
	if errors.Is(err, ErrDeviceFailed) {
		return "On-device transcription failed. Try again."
	}
	if errors.Is(err, ErrNoTranscriber) {
		return "Cloud transcription is not set up. Sign in to use API dictation."
	}
	var typed *backend.Error
	if errors.As(err, &typed) {
		return backendFailureMessage(typed)
	}
	if message, ok := microphoneFailureMessage(err); ok {
		return message
	}
	return "Dictation failed. Try again."
}

func microphoneFailureMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, platform.ErrNotFound):
		return "The microphone was not found. Connect it, or put another one first in Dictation Settings → Microphones.", true
	case errors.Is(err, platform.ErrDenied):
		return "Microphone access is denied. Enable it in System Settings → Privacy & Security → Microphone.", true
	case unsupportedSystem(err):
		return "Dictation is not available on this system yet.", true
	case errors.Is(err, platform.ErrUnsupported):
		return "The microphone could not be used just now. Try again.", true
	}
	return "", false
}

// backendFailureMessage explains a failed backend call. It is checked before the microphone's errors because a lost
// connection carries the OS error behind it, which must not read as a microphone or system failure.
func backendFailureMessage(typed *backend.Error) string {
	switch typed.Kind {
	case backend.KindUnauthorized:
		return "Sign in to use API dictation."
	case backend.KindInsufficientCredits:
		return "Not enough credits for API dictation. Add credits or try again later."
	case backend.KindRateLimited:
		return "Too many dictations right now. Wait a moment and try again."
	case backend.KindTimeout:
		return "Cloud transcription timed out. Try a shorter recording."
	case backend.KindOffline:
		return "Cloud transcription is unavailable. Check your connection and try again."
	case backend.KindIncompatible:
		return "This version of Nevermind is too old for API dictation. Update to keep dictating."
	case backend.KindServer:
		return "API dictation is unavailable right now. Try again in a moment."
	}
	if typed.Message != "" {
		return typed.Message
	}
	return "Dictation failed. Try again."
}
