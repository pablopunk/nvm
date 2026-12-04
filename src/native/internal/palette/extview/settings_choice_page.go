package extview

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

const currentChoiceAccessory = "Current"

// choiceAction pushes the row's choices as a list, with the stored one chosen, so the arrow keys move between them and
// Enter saves one. Its payload is the setting key and the choices, so a refresh that aims the row at another key or lists
// other choices rebuilds an open action menu.
func (s *Session) choiceAction(row api.SettingRow) search.Action {
	payload := string(mustJSON(struct {
		Setting string
		Choices []string
	}{row.Setting, choiceValuesAndTitles(row.Choices)}))
	return search.Action{Title: orDefault(row.ActionTitle, "Choose…"), Dismiss: search.DismissNever, Payload: payload, Run: func(h search.Host) {
		h.Push(s.settingChoicePage(row))
	}}
}

func (s *Session) settingChoicePage(row api.SettingRow) *palette.View {
	current := s.storedChoice(row)
	return &palette.View{Title: row.Title, Placeholder: "Search " + row.Title, SelectID: choiceRowID(current),
		Search: func(query string) []search.Item { return s.settingChoiceRows(row, current, query) }}
}

// storedChoice is the value the row's setting holds now, or nothing when the host cannot read it.
func (s *Session) storedChoice(row api.SettingRow) string {
	value, err := s.readSetting(row)
	if err != nil {
		return ""
	}
	return decodeString(value)
}

func (s *Session) settingChoiceRows(row api.SettingRow, current, query string) []search.Item {
	needle := strings.ToLower(query)
	rows := []search.Item{}
	for _, choice := range row.Choices {
		if needle == "" || strings.Contains(strings.ToLower(choice.Title), needle) {
			rows = append(rows, s.settingChoiceRow(row, choice, current))
		}
	}
	return rows
}

func (s *Session) settingChoiceRow(row api.SettingRow, choice api.SettingChoice, current string) search.Item {
	item := search.Item{ID: choiceRowID(choice.Value), Title: choice.Title, Icon: orDefault(choice.Icon, row.Icon)}
	if choice.Image != nil {
		item.Image, item.ImageDark, item.ImageShape = s.bitmap(choice.Image), s.darkBitmap(choice.Image), imageShape(choice.Image)
	}
	if choice.Value == current {
		item.Accessory = currentChoiceAccessory
	}
	item.Actions = []search.Action{{Title: "Choose", Dismiss: search.DismissNever, Run: func(h search.Host) {
		h.Pop()
		s.saveSetting(h, row, mustJSON(choice.Value))
	}}}
	return item
}

// choiceValuesAndTitles leave out each choice's picture, which can be a large data URL and changes no saved value.
func choiceValuesAndTitles(choices []api.SettingChoice) []string {
	out := make([]string, 0, 2*len(choices))
	for _, choice := range choices {
		out = append(out, choice.Value, choice.Title)
	}
	return out
}

func choiceRowID(value string) string {
	return "choice:" + value
}
