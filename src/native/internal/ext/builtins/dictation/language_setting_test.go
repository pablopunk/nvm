package dictation

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestTheLanguageRowOffersAutomaticAndTheLanguagesTheModelLists(t *testing.T) {
	ctx := newContext()
	row := settingsRow(t, openSettingsAndListMicrophones(t, New(Legacy{}), ctx), SettingLanguage)
	want := []string{languageAutomatic, "en", "es"}
	if row.Kind != api.SettingRowChoice || len(row.Choices) != len(want) {
		t.Fatalf("language row %+v; want a choice of %v", row, want)
	}
	for i, choice := range row.Choices {
		if choice.Value != want[i] {
			t.Fatalf("choices = %+v; want %v", row.Choices, want)
		}
	}
}

func TestAModelThatListsNoLanguagesHasNoLanguageRow(t *testing.T) {
	if _, ok := languageRow(api.DictationDeviceModel{Status: api.DictationModelMissing}); ok {
		t.Fatal("a model with no languages got a language row")
	}
}

func TestOnDeviceDictationNamesTheChosenLanguage(t *testing.T) {
	ctx := newContext()
	ctx.dictation.model.Status = api.DictationModelReady
	ctx.settings.choose(t, map[string]any{SettingEngine: "device", SettingLanguage: "es"})
	dictate(t, New(Legacy{}), ctx)
	if len(ctx.dictation.starts) != 1 || ctx.dictation.starts[0].Language != "es" {
		t.Fatalf("starts = %+v; want one dictation in Spanish", ctx.dictation.starts)
	}
}

func TestAutomaticOrAnUnlistedLanguageLetsTheModelDetectIt(t *testing.T) {
	for _, stored := range []string{languageAutomatic, "sv"} {
		ctx := newContext()
		ctx.dictation.model.Status = api.DictationModelReady
		ctx.settings.choose(t, map[string]any{SettingEngine: "device", SettingLanguage: stored})
		dictate(t, New(Legacy{}), ctx)
		if len(ctx.dictation.starts) != 1 || ctx.dictation.starts[0].Language != "" {
			t.Fatalf("stored %q: starts = %+v; want the language left to the model", stored, ctx.dictation.starts)
		}
	}
}

func TestCloudDictationNamesNoLanguage(t *testing.T) {
	ctx := newContext()
	ctx.dictation.available = true
	ctx.settings.choose(t, map[string]any{SettingEngine: "cloud", SettingLanguage: "es"})
	dictate(t, New(Legacy{}), ctx)
	if len(ctx.dictation.starts) != 1 || ctx.dictation.starts[0].Language != "" {
		t.Fatalf("starts = %+v; want the cloud dictation without a language", ctx.dictation.starts)
	}
}
