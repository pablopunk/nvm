package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/dictation"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/snippets"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

const weatherID = "fixture.weather"

type workflowExtensions struct {
	weatherEnabled bool
}

func (f *workflowExtensions) List() []api.ExtensionRecord {
	return []api.ExtensionRecord{{ID: weatherID, Title: "Weather", Enabled: f.weatherEnabled}}
}

func (f *workflowExtensions) Disable(id string) error {
	if id != weatherID {
		return api.ErrInvalidInput
	}
	f.weatherEnabled = false
	return nil
}

func (*workflowExtensions) OpenReview(string) error           { return api.ErrNotAvailable }
func (*workflowExtensions) SetMenuBarItem(string, bool) error { return api.ErrNotAvailable }
func (*workflowExtensions) SetWidgets(string, bool) error     { return api.ErrNotAvailable }
func (*workflowExtensions) OrderWidgets([]string) error       { return api.ErrNotAvailable }

type workflowPreferences struct {
	copyToClipboard bool
}

func (*workflowPreferences) DeclaredPreferences() []manager.ExtensionPreferences {
	manifest := dictation.New(dictation.Legacy{}).Manifest()
	for _, setting := range manifest.Settings {
		if setting.ID == dictation.SettingClipboard {
			return []manager.ExtensionPreferences{{ID: manifest.ID, Title: manifest.Title, Settings: []api.SettingDefinition{setting}}}
		}
	}
	return nil
}

func (f *workflowPreferences) SettingValue(_, _ string) (json.RawMessage, error) {
	return json.Marshal(f.copyToClipboard)
}

func (f *workflowPreferences) SaveSettingForUser(id, key string, value json.RawMessage) error {
	if id != dictation.ID || key != dictation.SettingClipboard {
		return api.ErrInvalidInput
	}
	return json.Unmarshal(value, &f.copyToClipboard)
}

type workflowSnippets struct {
	entries map[string]string
}

func (*workflowSnippets) DeclaredAITools() []api.AIToolRecord {
	manifest := snippets.New(nil).Manifest()
	for _, tool := range manifest.AITools {
		if tool.Name == "create-snippet" {
			return []api.AIToolRecord{{
				ExtensionID: manifest.ID, ExtensionTitle: manifest.Title, Name: tool.Name, Description: tool.Description,
				InputSchema: tool.InputSchema, Class: manifest.EnforcedAIToolClass(tool),
			}}
		}
	}
	return nil
}

func (f *workflowSnippets) DispatchAITool(_ context.Context, plan protocol.ToolPlan) (json.RawMessage, error) {
	var args struct {
		Keyword string `json:"keyword"`
		Text    string `json:"text"`
	}
	if err := json.Unmarshal(plan.Args, &args); err != nil {
		return nil, err
	}
	if _, exists := f.entries[args.Keyword]; exists {
		return nil, fmt.Errorf("snippet keyword already in use: %w", api.ErrInvalidInput)
	}
	f.entries[args.Keyword] = args.Text
	return json.Marshal(args)
}

const updatesAction = "command:check-for-updates"

type workflowPalette struct {
	opened []string
}

func (*workflowPalette) Search(_ context.Context, query string) []codemode.PaletteHit {
	var hits []codemode.PaletteHit
	for _, hit := range []codemode.PaletteHit{
		{Item: api.PaletteItem{Title: "Clipboard History", Kind: api.PaletteExtensionCommand, Extension: "Clipboard"},
			Target: codemode.PaletteTarget{Identity: clipboardAction, Operation: clipboardAction}},
		{Item: api.PaletteItem{Title: "Check for Updates", Kind: api.PaletteCommand},
			Target: codemode.PaletteTarget{Identity: updatesAction, Operation: updatesAction}},
	} {
		title := strings.ToLower(hit.Item.Title)
		matches := true
		for _, word := range strings.Fields(strings.ToLower(query)) {
			matches = matches && strings.Contains(title, word)
		}
		if matches {
			hits = append(hits, hit)
		}
	}
	return hits
}

func (f *workflowPalette) Prepare(ctx context.Context, target codemode.PaletteTarget) (codemode.PaletteOpening, error) {
	for _, hit := range f.Search(ctx, "") {
		if hit.Target == target {
			return codemode.PaletteOpening{Item: hit.Item, Target: hit.Target, NavigationOnly: target.Identity == clipboardAction}, nil
		}
	}
	return codemode.PaletteOpening{}, api.ErrInvalidInput
}

func (f *workflowPalette) Open(ctx context.Context, opening codemode.PaletteOpening, _ string) error {
	if _, err := f.Prepare(ctx, opening.Target); err != nil {
		return err
	}
	f.opened = append(f.opened, opening.Target.Identity)
	return nil
}
