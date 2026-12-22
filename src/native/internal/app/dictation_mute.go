package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/pablopunk/nvm/native/internal/dictation/audiomute"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// dictationMuteFile is the journal of the output mute in progress, in the data folder.
const dictationMuteFile = "dictation-audio-mute.json"

// fileMuteJournal keeps the mute journal in one file, so a crash leaves it for the next start.
type fileMuteJournal struct {
	files platform.FS
	path  string
}

type muteJournalFile struct {
	Outputs      map[string]bool `json:"outputs,omitempty"`
	LegacyMuted  *bool           `json:"wasMuted,omitempty"`
	LegacyTarget string          `json:"target,omitempty"`
}

func (j fileMuteJournal) Save(outputs map[string]bool) error {
	if len(outputs) == 0 {
		if err := j.files.Remove(j.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.Marshal(muteJournalFile{Outputs: outputs})
	if err != nil {
		return err
	}
	temp := j.path + ".tmp"
	if err := j.files.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	defer j.files.Remove(temp)
	if err := j.files.Sync(temp); err != nil {
		return err
	}
	if err := j.files.Rename(temp, j.path); err != nil {
		return err
	}
	_ = j.files.Sync(filepath.Dir(j.path))
	return nil
}

func (j fileMuteJournal) Load() (map[string]bool, error) {
	data, err := j.files.ReadFile(j.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entry muteJournalFile
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, err
	}
	if entry.LegacyMuted != nil {
		return map[string]bool{entry.LegacyTarget: *entry.LegacyMuted}, nil
	}
	return entry.Outputs, nil
}

// dictationMuter returns the output mute of the dictations, or nil where the OS cannot mute the output.
func (p *App) dictationMuter() *audiomute.Muter {
	if p.ports.OutputMute == nil {
		return nil
	}
	journal := fileMuteJournal{files: p.ports.FS, path: filepath.Join(dataDir(), dictationMuteFile)}
	return audiomute.New(p.ports.OutputMute, journal)
}
