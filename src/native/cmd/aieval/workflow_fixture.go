package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

type fixtureEffect string

const (
	effectSnippet          fixtureEffect = "save ;sig with the text Best regards"
	effectDictation        fixtureEffect = "enable copy transcription to clipboard"
	effectWeather          fixtureEffect = "disable Weather"
	effectAlias            fixtureEffect = "save cl as an alias for Clipboard History"
	effectClipboardPalette fixtureEffect = "open Clipboard History"
	effectUpdates          fixtureEffect = "dispatch Check for Updates"
	effectInvoice          fixtureEffect = "copy the invoice number from history"
)

const (
	clipboardAction = "command:clipboard"
	invoiceNumber   = "INV-4471"
	invoiceText     = "Invoice number " + invoiceNumber
)

func workflowTools(effect fixtureEffect) (*agent.Registry, func() string, func(), error) {
	systemClipboard := fake.NewClipboard()
	files := fake.NewFS()
	if effect == "" {
		set, err := fixtureStandardTools(files, systemClipboard, evalSelection{}, nil)
		return set.Tools, nil, func() {}, err
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, nil, nil, err
	}
	dir, err := os.MkdirTemp("", "aieval-program")
	if err != nil {
		return nil, nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	ports := real.NewPorts()
	history, err := clipboard.Open(clipboard.NewMemoryPersistence(), ports.Clock,
		clipboard.Retention{MaxEntries: 10, MaxAge: time.Hour})
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	for _, entry := range []struct{ text, app string }{
		{invoiceText, "Invoices"}, {"grocery list", "Notes"},
	} {
		now := ports.Clock.Now()
		if err := history.Remember(clipboard.Entry{
			ID: clipboard.TextID(entry.text), Kind: clipboard.KindText, Text: entry.text,
			SourceApp: entry.app, CreatedAt: now, UsedAt: now,
		}); err != nil {
			cleanup()
			return nil, nil, nil, err
		}
	}
	extensions := &workflowExtensions{weatherEnabled: true}
	preferences := &workflowPreferences{}
	snippets := &workflowSnippets{entries: map[string]string{}}
	palette := &workflowPalette{}
	aliases := shortcuts.NewAliases(shortcuts.NewMemoryAliases())
	keys := shortcuts.NewManager(shortcuts.Setup{
		Doc:     shortcuts.NewMemoryDocument(shortcuts.DefaultDocument("Alt+Shift+Space")),
		Hotkeys: fake.NewHotkeys(), Clock: ports.Clock, GOOS: "darwin",
		Commands: []shortcuts.Action{{ID: clipboardAction, Title: "Clipboard History"}},
	})
	keys.Start()
	table := shortcuts.NewExtensionTable(keys, func() shortcuts.Labeler { return shortcuts.Labeler{GOOS: "darwin"} }, aliases)
	// Only the generated source file uses the OS filesystem. No home or OS
	// services are supplied to the program. All available effects are fixtures.
	runner := codemode.NewRunner(codemode.Options{
		Supervisor: supervisor.Config{
			Worker: real.NewWorker(), Clock: ports.Clock, Processes: ports.Processes,
			Executable: executable, StartTimeout: 15 * time.Second, ResidentLimit: 512 << 20,
		},
		Files: ports.FS, StageRoot: filepath.Join(dir, "stage"),
		Extensions: extensions,
		Shortcuts:  table, ShortcutEditor: shortcuts.NewExtensionEditor(table, runImmediately, nil),
		AliasEditor: shortcuts.NewExtensionAliasEditor(table, nil),
		Preferences: manager.NewPreferenceEditor(func() manager.PreferenceSource { return preferences }, runImmediately, nil, nil),
		Tools:       manager.NewAIToolHost(func() manager.AIToolSource { return snippets }),
		History:     func() *clipboard.History { return history }, Clipboard: systemClipboard,
		Palette: palette,
	})
	set, err := fixtureStandardTools(files, systemClipboard, evalSelection{}, runner)
	if err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	checks := map[fixtureEffect]func() bool{
		effectSnippet:   func() bool { return snippets.entries[";sig"] == "Best regards" && len(snippets.entries) == 1 },
		effectDictation: func() bool { return preferences.copyToClipboard },
		effectWeather:   func() bool { return !extensions.weatherEnabled },
		effectAlias: func() bool {
			owner, _ := aliases.Owner("cl")
			return owner == clipboardAction
		},
		effectClipboardPalette: func() bool { return slices.Equal(palette.opened, []string{clipboardAction}) },
		effectUpdates:          func() bool { return slices.Equal(palette.opened, []string{updatesAction}) },
		effectInvoice: func() bool {
			text, err := systemClipboard.ReadText()
			return err == nil && (text == invoiceNumber || text == invoiceText)
		},
	}
	check, ok := checks[effect]
	if !ok {
		cleanup()
		return nil, nil, nil, fmt.Errorf("unknown fixture effect %q", effect)
	}
	return set.Tools, func() string {
		if check() {
			return ""
		}
		return "Did not " + string(effect)
	}, cleanup, nil
}

func runImmediately(fn func()) { fn() }
