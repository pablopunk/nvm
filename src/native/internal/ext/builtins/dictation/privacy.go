package dictation

import "github.com/pablopunk/nvm/native/internal/ext/api"

// sendsDataOffThisDevice is why Preferences cannot change the settings that send the user's words or screen text to
// Fast AI: only the user turns them on or off, on the Dictation Settings page.
const sendsDataOffThisDevice = "it sends the user's words or screen text off this device, so only the user changes it, in Dictation Settings"

// sendsAudioOffThisDevice is why Preferences cannot change where speech becomes text: the cloud receives the user's
// recordings, so only the user moves dictation off this device, or back.
const sendsAudioOffThisDevice = "the cloud receives the user's recordings, so only the user changes it, in Dictation Settings"

// orderedOnTheMicrophonesPage is why Preferences cannot change the microphones: Dictation learns them as the host
// lists them, and only the user orders or forgets them.
const orderedOnTheMicrophonesPage = "Dictation learns the microphones as they connect, so only the user orders them, in Dictation Settings"

// ChangedOnlyInDictationSettings names the settings no extension or AI program may change through Preferences, with
// why. Each needs the user's own choice on the Dictation Settings page.
func ChangedOnlyInDictationSettings() map[api.SettingRef]string {
	return map[api.SettingRef]string{
		{Extension: ID, Setting: SettingCleanup}:     sendsDataOffThisDevice,
		{Extension: ID, Setting: SettingScreen}:      sendsDataOffThisDevice,
		{Extension: ID, Setting: SettingEngine}:      sendsAudioOffThisDevice,
		{Extension: ID, Setting: SettingMicrophones}: orderedOnTheMicrophonesPage,
	}
}
