package api

import (
	"errors"
	"fmt"
	"slices"
)

// SettingRowKind is how a settings row is drawn and edited: toggle flips a boolean, choice picks one of Choices,
// recorder opens the host's shortcut recorder, text edits a string, and action runs its Action; see SettingRowStatus.
type SettingRowKind string

const (
	SettingRowToggle   SettingRowKind = "toggle"
	SettingRowChoice   SettingRowKind = "choice"
	SettingRowRecorder SettingRowKind = "recorder"
	SettingRowText     SettingRowKind = "text"
	SettingRowAction   SettingRowKind = "action"
	// SettingRowStatus is a top-level row that only says where something stands, such as a chosen device that is not
	// connected. It stores nothing, runs nothing, cannot be selected, and is never one of another row's Also.
	SettingRowStatus SettingRowKind = "status"
)

// settingRowLimit bounds the rows of one settings view, counting the extra actions of each row.
const settingRowLimit = 200

// SettingChoice is one value of a choice row.
type SettingChoice struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

// SettingRow is one row of a settings view, storing Setting.
type SettingRow struct {
	ID          string          `json:"id"`
	Kind        SettingRowKind  `json:"kind"`
	Setting     string          `json:"setting,omitempty"`
	Title       string          `json:"title"`
	Subtitle    string          `json:"subtitle,omitempty"`
	Icon        string          `json:"icon,omitempty"`
	Accessory   string          `json:"accessory,omitempty"`
	ActionTitle string          `json:"actionTitle,omitempty"`
	Choices     []SettingChoice `json:"choices,omitempty"`
	// ChoiceImages pictures choices in the list by value.
	ChoiceImages map[string]Image `json:"choiceImages,omitempty"`
	Action       *Action          `json:"action,omitempty"`
	Also         []SettingRow     `json:"also,omitempty"`
	// Shows names a shared setting of another built-in: the row's accessory is the display text that built-in publishes,
	// until it has published one. The built-in must list the setting in its manifest's Reads.
	Shows *SettingRef `json:"shows,omitempty"`
}

// SettingsSpec is a settings view's rows.
type SettingsSpec struct {
	Rows []SettingRow `json:"rows"`
}

// SettingsView is a settings page.
func SettingsView(title string, rows ...SettingRow) View {
	return View{Kind: ViewSettings, Title: title, Settings: &SettingsSpec{Rows: rows}}
}

// Validate checks every row: its kind, its setting or action, its choices, and that row ids are unique. Setting ids
// are checked against the manifest by the host, which owns the declarations.
func (s SettingsSpec) Validate() error {
	seen := map[string]bool{}
	count := 0
	for _, row := range s.Rows {
		if err := validateSettingRow(row, seen, &count, true); err != nil {
			return err
		}
	}
	return nil
}

func validateSettingRow(row SettingRow, seen map[string]bool, count *int, primary bool) error {
	*count++
	if *count > settingRowLimit {
		return fmt.Errorf("a settings view has at most %d rows and actions", settingRowLimit)
	}
	if row.ID == "" || len(row.ID) > maxSettingIDLength {
		return fmt.Errorf("settings row %q needs an id of at most %d characters", row.Title, maxSettingIDLength)
	}
	if seen[row.ID] {
		return fmt.Errorf("settings row id %q is used twice", row.ID)
	}
	seen[row.ID] = true
	if row.Title == "" {
		return fmt.Errorf("settings row %q needs a title", row.ID)
	}
	if err := validateSettingRowKind(row); err != nil {
		return err
	}
	if err := validateSharedDisplayRow(row); err != nil {
		return err
	}
	if !primary && row.Kind == SettingRowStatus {
		return fmt.Errorf("settings row %q: a status row is a top-level row, not an extra action in Also", row.ID)
	}
	if !primary && len(row.Also) > 0 {
		return fmt.Errorf("settings row %q: an extra action cannot have its own extra actions", row.ID)
	}
	for _, also := range row.Also {
		if err := validateSettingRow(also, seen, count, false); err != nil {
			return err
		}
	}
	return nil
}

// validateSettingRowKind checks that the fields a row kind needs are present and the ones it does not need are absent.
func validateSettingRowKind(row SettingRow) error {
	switch row.Kind {
	case SettingRowToggle, SettingRowRecorder, SettingRowText:
		if len(row.Choices) > 0 || len(row.ChoiceImages) > 0 {
			return fmt.Errorf("settings row %q (%s) takes no choices", row.ID, row.Kind)
		}
		return requireSetting(row)
	case SettingRowChoice:
		if err := requireSetting(row); err != nil {
			return err
		}
		if err := validateChoices(row); err != nil {
			return err
		}
		return validateChoiceImages(row)
	case SettingRowAction:
		if row.Setting != "" || len(row.Choices) > 0 {
			return fmt.Errorf("settings row %q: an action row stores no setting or choices", row.ID)
		}
		if row.Action == nil {
			return fmt.Errorf("settings row %q: an action row needs an action", row.ID)
		}
		return row.Action.Validate()
	case SettingRowStatus:
		if row.Setting != "" || len(row.Choices) > 0 || row.Action != nil || len(row.Also) > 0 {
			return fmt.Errorf("settings row %q: a status row stores no setting and has no choices or actions", row.ID)
		}
		return nil
	}
	return fmt.Errorf("settings row %q has unknown kind %q", row.ID, row.Kind)
}

// validateChoiceImages checks that every picture names one of the row's choices.
func validateChoiceImages(row SettingRow) error {
	for value := range row.ChoiceImages {
		if !slices.ContainsFunc(row.Choices, func(choice SettingChoice) bool { return choice.Value == value }) {
			return fmt.Errorf("settings row %q pictures choice %q, which it does not list", row.ID, value)
		}
	}
	return nil
}

func requireSetting(row SettingRow) error {
	if row.Setting == "" {
		return fmt.Errorf("settings row %q (%s) needs a setting", row.ID, row.Kind)
	}
	if !settingIDPattern.MatchString(row.Setting) {
		return fmt.Errorf("settings row %q names setting %q, which is not a valid setting id", row.ID, row.Setting)
	}
	if row.Action != nil {
		return fmt.Errorf("settings row %q (%s) takes no action", row.ID, row.Kind)
	}
	return nil
}

func validateChoices(row SettingRow) error {
	if len(row.Choices) < 2 {
		return fmt.Errorf("settings row %q needs at least two choices", row.ID)
	}
	return validateChoiceList(fmt.Sprintf("settings row %q", row.ID), row.Choices)
}

// validateChoiceList checks that every choice has a value and a title and that no value repeats. owner names the row or
// setting in the error.
func validateChoiceList(owner string, choices []SettingChoice) error {
	values := map[string]bool{}
	for _, choice := range choices {
		if choice.Value == "" || choice.Title == "" {
			return errors.New("every setting choice needs a value and a title")
		}
		if values[choice.Value] {
			return fmt.Errorf("%s repeats choice %q", owner, choice.Value)
		}
		values[choice.Value] = true
	}
	return nil
}
