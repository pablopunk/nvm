// Package codemode lets an AI conversation drive Nevermind through one tool, run_program. The model writes the body of a
// short Go program against the Extension API; the host checks it (package program), runs it in a throwaway child of the
// extension runtime, and answers every service call the program makes through a gate. The gate is the security
// boundary: it lives in Go, outside the model and outside the sidecar, and decides for each call whether it may run,
// whether the user must allow it first, and what the model is told about it. Nothing the program or the model says
// changes that decision.
//
// Layer: ai. It imports the agent package, the extension runtime (supervisor, services, protocol) and the notes store. Shortcuts, jobs, extensions, preferences, extension tools and the clipboard history reach it through the services' ports; the palette through PaletteHost, which only the gate serves; file changes through the files service, after the ai guard and the gate's own checks of the disk; apps and windows through the desktop services and the host's effect policy.
package codemode

//go:generate go run ../builder/apiref/gen -api ../../ext/api -subset Notes,Shortcuts,Jobs,Extensions,Preferences,Tools -package codemode -var apiSubset -out reference_gen.go
//go:generate go run ../builder/apiref/gen -api ../../ext/api -subset Clipboard -package codemode -var clipboardAPI -out reference_clipboard_gen.go
//go:generate go run ../builder/apiref/gen -api ../../ext/api -subset Palette -package codemode -var paletteSubset -out palette_reference_gen.go
//go:generate go run ../builder/apiref/gen -api ../../ext/api -subset Desktop().Files -package codemode -var filesAPI -out files_reference_gen.go
//go:generate go run ../builder/apiref/gen -api ../../ext/api -subset Desktop().Apps -package codemode -var appsAPI -out apps_reference_gen.go
//go:generate go run ../builder/apiref/gen -api ../../ext/api -subset Desktop().WindowManagement -package codemode -var windowsAPI -out windows_reference_gen.go
