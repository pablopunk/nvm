package dictation

import (
	"slices"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// savedMicrophone is one microphone dictation has seen, as the microphones setting keeps it: its id and the title it
// had when last listed. The id "default" is the system microphone.
type savedMicrophone struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// maxSavedMicrophones bounds the microphones remembered, so a setting written by hand cannot grow without end.
const maxSavedMicrophones = 64

// initialMicrophones is the order a new install starts with: the system microphone alone.
func initialMicrophones() []savedMicrophone {
	return []savedMicrophone{{ID: defaultDeviceID, Title: systemDefaultTitle}}
}

// normalMicrophones is saved as dictation reads it: each id once, none empty, at most maxSavedMicrophones, and the
// system microphone always there, last when the setting left it out.
func normalMicrophones(saved []savedMicrophone) []savedMicrophone {
	seen := map[string]bool{}
	others := 0
	out := make([]savedMicrophone, 0, len(saved)+1)
	for _, mic := range saved {
		if mic.ID == "" || seen[mic.ID] || mic.ID != defaultDeviceID && others == maxSavedMicrophones-1 {
			continue
		}
		seen[mic.ID] = true
		if mic.ID == defaultDeviceID {
			mic.Title = systemDefaultTitle
		} else {
			others++
		}
		out = append(out, mic)
	}
	if !seen[defaultDeviceID] {
		out = append(out, initialMicrophones()...)
	}
	return out
}

// microphoneIDs are the ids of saved, in order: the order a dictation asks the host to try.
func microphoneIDs(saved []savedMicrophone) []string {
	ids := make([]string, len(saved))
	for i, mic := range saved {
		ids[i] = mic.ID
	}
	return ids
}

// withListed adds each listed microphone not saved yet at the end, so a new one never takes over, and takes each saved
// one's title as listed now. It reports whether anything changed.
func withListed(saved []savedMicrophone, devices []api.DictationDevice) ([]savedMicrophone, bool) {
	out := slices.Clone(saved)
	changed := false
	for _, device := range devices {
		if device.ID == "" || device.ID == defaultDeviceID {
			continue
		}
		at := slices.IndexFunc(out, func(mic savedMicrophone) bool { return mic.ID == device.ID })
		switch {
		case at < 0:
			out = append(out, savedMicrophone{ID: device.ID, Title: device.Title})
			changed = true
		case device.Title != "" && out[at].Title != device.Title:
			out[at].Title = device.Title
			changed = true
		}
	}
	return normalMicrophones(out), changed
}

// inOrder is saved in the order of ids, the order the user put the rows in. A saved microphone ids leave out, one
// learned while the user moved rows, goes at the end, where learning put it; an id no longer saved is dropped.
func inOrder(saved []savedMicrophone, ids []string) []savedMicrophone {
	byID := make(map[string]savedMicrophone, len(saved))
	for _, mic := range saved {
		byID[mic.ID] = mic
	}
	out := make([]savedMicrophone, 0, len(saved))
	placed := map[string]bool{}
	for _, id := range ids {
		if mic, ok := byID[id]; ok && !placed[id] {
			out = append(out, mic)
			placed[id] = true
		}
	}
	for _, mic := range saved {
		if !placed[mic.ID] {
			out = append(out, mic)
		}
	}
	return normalMicrophones(out)
}

// withoutMicrophone is saved without id. The system microphone is never forgotten.
func withoutMicrophone(saved []savedMicrophone, id string) []savedMicrophone {
	if id == defaultDeviceID {
		return saved
	}
	return slices.DeleteFunc(slices.Clone(saved), func(mic savedMicrophone) bool { return mic.ID == id })
}

// connected reports whether the microphone id is listed now. The system microphone always is.
func connected(devices []api.DictationDevice, id string) bool {
	return isDefaultDevice(id) || slices.ContainsFunc(devices, func(device api.DictationDevice) bool { return device.ID == id })
}

// nextMicrophone is the saved microphone the next dictation records from, as far as the listed devices tell: the
// first that is connected. The host may still give way to the next one when it does not open.
func nextMicrophone(saved []savedMicrophone, devices []api.DictationDevice) savedMicrophone {
	for _, mic := range saved {
		if connected(devices, mic.ID) {
			return mic
		}
	}
	return initialMicrophones()[0]
}

// nextMicrophoneTitle names the microphone the next dictation records from: its listed title, and the device the
// system microphone stands for when it is the one.
func nextMicrophoneTitle(saved []savedMicrophone, devices []api.DictationDevice) string {
	mic := nextMicrophone(saved, devices)
	if title := deviceTitle(devices, mic.ID); title != "" && !isDefaultDevice(mic.ID) {
		return title
	}
	if isDefaultDevice(mic.ID) {
		if title := deviceTitle(devices, defaultDeviceID); title != "" {
			return systemDefaultTitle + " · " + title
		}
		return systemDefaultTitle
	}
	return mic.Title
}

// learnMicrophones saves the listed microphones dictation has not seen, when there are any, and returns the
// microphones as saved. The session serializes it with every other change of the order, so none is lost.
func (e Extension) learnMicrophones(ctx api.Context, devices []api.DictationDevice) []savedMicrophone {
	e.session.orderMu.Lock()
	defer e.session.orderMu.Unlock()
	saved := readSettings(ctx).Microphones
	learned, changed := withListed(saved, devices)
	if changed && ctx.Settings().Set(SettingMicrophones, learned) == nil {
		return learned
	}
	return saved
}

// changeMicrophones saves change applied to the microphones as saved now, serialized with learning.
func (e Extension) changeMicrophones(ctx api.Context, change func([]savedMicrophone) []savedMicrophone) error {
	e.session.orderMu.Lock()
	defer e.session.orderMu.Unlock()
	return ctx.Settings().Set(SettingMicrophones, change(readSettings(ctx).Microphones))
}

// publishNextMicrophone publishes the title of the microphone the next dictation records from, for the Settings page's
// Dictation row.
func publishNextMicrophone(ctx api.Context, saved []savedMicrophone, devices []api.DictationDevice) {
	_ = ctx.Settings().PublishDisplay(SettingDevice, nextMicrophoneTitle(saved, devices))
}
