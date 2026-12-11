package dictation

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/dictation/devicemodel"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func TestTheDeviceReadsSpeechInTheLanguageItWasGiven(t *testing.T) {
	rig := newDeviceRig(t, true)
	rig.device.UseLanguage("es")
	if _, err := rig.device.Transcribe(context.Background(), Segment{OperationID: "op", File: segmentOf(2, 0)}); err != nil {
		t.Fatal(err)
	}
	rig.device.UseLanguage("")
	if _, err := rig.device.TranscribePCM(context.Background(), make([]int16, 100)); err != nil {
		t.Fatal(err)
	}
	if got := rig.speech.Languages(); !slices.Equal(got, []string{"es", ""}) {
		t.Fatalf("languages = %q; want Spanish, then detection", got)
	}
}

// newLanguageEngine is an engine whose on-device model is downloaded and lists English and Spanish.
func newLanguageEngine(t *testing.T) (*Engine, *fake.Microphone) {
	t.Helper()
	files := fake.NewFS()
	manifest := devicemodel.Manifest{Name: "tiny", Files: []devicemodel.File{{Name: "model.gguf", Size: 3}},
		Languages: []devicemodel.Language{{Code: "en", Title: "English"}, {Code: "es", Title: "Spanish"}}}
	_ = files.MkdirAll("/models/tiny", 0o755)
	if err := files.WriteFile("/models/tiny/model.gguf", []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	mic := fake.NewMicrophone()
	engine := NewEngine(EngineConfig{Microphone: mic, Codec: fake.NewOpusCodec(), Speech: fake.NewSpeechRecognizer(),
		Model: devicemodel.New(files, fake.NewDownloads(), "/models", manifest)})
	return engine, mic
}

func TestTheDeviceModelReportsTheLanguagesItTranscribes(t *testing.T) {
	engine, _ := newLanguageEngine(t)
	want := []api.DictationLanguage{{Code: "en", Title: "English"}, {Code: "es", Title: "Spanish"}}
	if got := engine.DeviceModel().Languages; !slices.Equal(got, want) {
		t.Fatalf("languages = %+v; want %+v", got, want)
	}
}

func TestADeviceDictationInALanguageTheModelDoesNotListDoesNotStart(t *testing.T) {
	engine, mic := newLanguageEngine(t)
	err := engine.Start(api.DictationStartOptions{Engine: api.DictationEngineDevice, Language: "sv"})
	if !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("Start = %v; want invalid input", err)
	}
	if opened := mic.Opened(); len(opened) != 0 {
		t.Fatalf("opened %v; want the microphone left closed", opened)
	}
}
