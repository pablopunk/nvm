package settings

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// TestChoiceRowsOfferTheDeclaredChoices checks the manifest is consistent and every choice row offers exactly the
// choices its setting declares, so a write from the row is one the host accepts.
func TestChoiceRowsOfferTheDeclaredChoices(t *testing.T) {
	if err := New().Manifest().ValidateBuiltIn(); err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	for _, row := range pageRows(true) {
		if row.Kind != api.SettingRowChoice {
			continue
		}
		declared := declaredChoices(row.Setting)
		if len(declared) == 0 || !slices.EqualFunc(row.Choices, declared, sameValueAndTitle) {
			t.Errorf("row %q choices = %v; want the declared %v", row.ID, row.Choices, declared)
		}
	}
}

// sameValueAndTitle compares what a write stores and what the row names, leaving out the picture only a row carries.
func sameValueAndTitle(a, b api.SettingChoice) bool {
	return a.Value == b.Value && a.Title == b.Title
}

func TestChoiceSettingsRefuseUnknownValues(t *testing.T) {
	refused := map[string]string{
		SettingUpdateChannel: `"beta"`, SettingMenuBarIconStyle: `"rainbow"`, SettingSearchEngine: `"altavista"`, SettingClipboardLimit: `"7"`,
	}
	for _, definition := range declaredSettings() {
		value, ok := refused[definition.ID]
		if ok && definition.CheckValue([]byte(value)) == nil {
			t.Errorf("setting %q accepted %s", definition.ID, value)
		}
	}
}

// TestClipboardHistorySizeChoicesNameTheirUnit checks the sizes read as "300 items" wherever a choice's title is shown:
// the settings page and the question the built-in AI asks before it changes the size.
func TestClipboardHistorySizeChoicesNameTheirUnit(t *testing.T) {
	for _, choice := range declaredChoices(SettingClipboardLimit) {
		if choice.Title != choice.Value+" items" {
			t.Errorf("clipboard history size choice %q is titled %q; want %q", choice.Value, choice.Title, choice.Value+" items")
		}
	}
}
