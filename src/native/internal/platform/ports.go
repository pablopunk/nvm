package platform

// Ports is the complete set of OS and network intents one composition root wires: the real set in
// production (platform/real) and a fake set in tests (platform/fake). Features receive only the ports
// they use, through narrow parameters; this struct exists for the composition root and for tests that
// need the whole platform at once.
type Ports struct {
	Clock     Clock
	OSRelease OSRelease
	FS        FS
	HTTP      HTTP
	// PublicHTTP fetches public web pages and images for link previews. It refuses every destination that
	// is not a public address at connect time (see HTTP and netpolicy.go); HTTP stays unrestricted for the
	// backend and its local development servers.
	PublicHTTP HTTP
	// LocalPrograms starts approved MCP server programs with an explicit environment; ToolServerHTTP reaches remote
	// MCP servers with direct connections and the exact approved request target. Only the tool servers feature uses
	// them.
	LocalPrograms  LocalPrograms
	ToolServerHTTP ToolServerHTTP
	// Resolver looks up host names for the public network port's pre-check.
	Resolver     Resolver
	Clipboard    Clipboard
	Paster       Paster
	SelectedText SelectedText
	// PrimarySelection reads the selected text without a keystroke, where the OS keeps a primary selection.
	PrimarySelection PrimarySelection
	Shell            Shell
	Screens          Screens
	Notifier         Notifier
	Keychain         Keychain
	DeepLinks        DeepLinks
	Processes        Processes
	// AppProcesses lists an app's processes and force quits one of them by its identity, not its number.
	AppProcesses AppProcesses
	Helper       Helper
	// Commands runs the programs extensions ask the shell helpers to run.
	Commands    Commands
	Hotkeys     Hotkeys
	Focus       Focus
	Tray        TrayHost
	Autostart   Autostart
	System      System
	Permissions Permissions
	Windows     WindowManager
	// FrontmostChanges reports each app that comes to the front. It is nil where the platform cannot tell.
	FrontmostChanges FrontmostChanges
	// AppLifecycle reports each app that starts or quits. It is nil where the platform cannot tell.
	AppLifecycle AppLifecycleChanges
	Desktops     DesktopSwitcher
	Capabilities Capabilities
	// Microphone records PCM for dictation; Opus encodes it. Both are used only by the dictation service.
	Microphone Microphone
	Opus       OpusCodec
	// Speech transcribes dictations on the device when the user chose the on-device model.
	Speech SpeechRecognizer
	// Downloads fetches files too large for memory, such as the on-device speech model.
	Downloads FileDownloader
	// Cameras lists the video inputs for camera views and the extension camera service.
	Cameras Cameras
	// FileDialog shows the operating system's file and folder choosers for extension form fields.
	FileDialog FileDialog
	// Text reads the text of image files and Capture saves screenshots for the screen OCR. Only the OCR service uses them.
	Text TextRecognizer
	// FilePictures draws a picture of any file. It is nil where the platform has no such service.
	FilePictures FilePictures
	Capture      ScreenCapturer
	// ScreenWindows records the window a summon opened over and captures it alone, for the AI's screen read.
	ScreenWindows ScreenWindows
	// OutputMute mutes the speakers while a dictation records. Only the dictation's audio mute uses it.
	OutputMute OutputMuter
	// FileDrag carries files out of the palette to other applications as a native drag.
	FileDrag FileDrag
	// DirectoryAccess reports whether the current process can write directory entries there, including group and ACL grants.
	DirectoryAccess DirectoryAccess
	// SystemShortcuts lists the shortcuts the OS has turned on. It is nil where the OS has no live source for them.
	SystemShortcuts SystemShortcuts
}
