package extview

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/search"
)

// saveSetting saves a row's new value and redraws, or says why it was not saved. A setting with a value check runs the
// check off the UI thread, since it may ask the OS, and saves on the UI thread only when the check accepts the value.
func (s *Session) saveSetting(h search.Host, row api.SettingRow, value json.RawMessage) {
	check := s.settingValueCheck(row)
	if check == nil {
		s.nextSettingSave(row.Setting)
		s.writeSettingAndRedraw(h, row, value)
		return
	}
	generation := s.nextSettingSave(row.Setting)
	safego.Go("extview.check-setting", func(context.Context) {
		err := check(value)
		s.onUI(func() {
			if s.settingSaves[row.Setting] != generation {
				return
			}
			if err != nil {
				s.reportSettingFailure(h, err)
				return
			}
			s.writeSettingAndRedraw(h, row, value)
		})
	})
}

// nextSettingSave marks a newer choice for setting, so a slower check of an earlier choice is discarded when it ends.
func (s *Session) nextSettingSave(setting string) uint64 {
	if s.settingSaves == nil {
		s.settingSaves = map[string]uint64{}
	}
	s.settingSaves[setting]++
	return s.settingSaves[setting]
}

func (s *Session) settingValueCheck(row api.SettingRow) func(json.RawMessage) error {
	if s.deps.SettingValueCheck == nil {
		return nil
	}
	return s.deps.SettingValueCheck(s.extID, row.Setting)
}

func (s *Session) writeSettingAndRedraw(h search.Host, row api.SettingRow, value json.RawMessage) {
	s.reportSettingFailure(h, s.writeSetting(row, value))
	h.Refresh()
}

func (s *Session) writeSetting(row api.SettingRow, value json.RawMessage) error {
	if s.deps.WriteSetting == nil {
		return errSettingsUnavailable
	}
	return s.deps.WriteSetting(s.extID, row.Setting, value)
}

// reportSettingFailure shows why a change was not saved, as a toast. A saved change shows nothing.
func (s *Session) reportSettingFailure(h search.Host, err error) {
	if err != nil {
		h.Toast(err.Error())
	}
}
