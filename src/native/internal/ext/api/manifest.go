package api

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	maxExtensionIDLength = 128
	reservedIDPrefix     = "nevermind."
)

var extensionIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)+$`)

// Identity is the stable identity of an extension. The ID never changes after publication:
// enablement, storage, secrets, global shortcuts and window restore keys are all keyed by it.
type Identity struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Manifest is the declarative header of an extension. The host reads it before any handler runs.
type Manifest struct {
	// APIVersion is the "major.minor" API version the extension was written against.
	APIVersion string `json:"apiVersion"`
	Identity
	Subtitle string `json:"subtitle,omitempty"`
	// Icon is the extension's own icon, a Lucide name such as "cloud-sun". Its rows, commands and widgets that name no
	// icon draw it, and so does its row in Extensions.
	Icon string `json:"icon,omitempty"`
	// Capabilities declare access the extension needs. Host services enforce the relevant declaration;
	// they are distinct from operating-system support and permissions, and do not grant either.
	Capabilities []Capability `json:"capabilities,omitempty"`
	// Settings are the user-visible settings the extension declares. Values are stored per extension, and
	// the declaration is the only way a setting exists: Settings.Set on an undeclared id is refused.
	Settings []SettingDefinition `json:"settings,omitempty"`
	// CommandTitles renames commands by their ID. A command shows the title here when one is set, and the title its code
	// declares otherwise. The palette's Rename writes here, so renaming a command never edits the code. Only titles are
	// renamed: a subtitle stays as the code declares it.
	CommandTitles map[string]string `json:"commandTitles,omitempty"`
	// ConvertedFrom names the 1.x source file this folder was converted from, such as toggle-system-theme-257c802c.ts.
	// On its first scan the folder takes that file's enabled state from 1.x, so a converted extension that was on stays
	// on. It is host metadata: extension code never reads it.
	ConvertedFrom string `json:"convertedFrom,omitempty"`
	// AIQuotaKey is the owner the extension's model calls count under, so they share a limit with the 1.x extension of
	// that name. Only a built-in may set it: a folder extension cannot borrow another owner's window.
	AIQuotaKey string `json:"aiQuotaKey,omitempty"`
	// Publishes lists the declared settings whose display text the built-in publishes for other built-ins to show, such
	// as the microphone a dictation uses. Reads lists the shared settings the built-in's settings rows show. Both are for
	// built-ins only.
	Publishes []string     `json:"publishes,omitempty"`
	Reads     []SettingRef `json:"reads,omitempty"`
	// AITools are the tools Nevermind's AI may call, which CallAITool runs; see AITool. Tools of a disabled extension are
	// not offered.
	AITools []AITool `json:"aiTools,omitempty"`
}

// Capability names an area of intended behaviour shown in the extension review screen.
type Capability string

const (
	CapabilityDesktopApps         Capability = "desktop.apps"
	CapabilityDesktopMenus        Capability = "desktop.menus"
	CapabilityDesktopFiles        Capability = "desktop.files"
	CapabilityDesktopClipboard    Capability = "desktop.clipboard"
	CapabilityDesktopSelection    Capability = "desktop.selection"
	CapabilityDesktopKeyboard     Capability = "desktop.keyboard"
	CapabilityWindowManagement    Capability = "desktop.window-management"
	CapabilityClipboardHistory    Capability = "clipboard.history"
	CapabilityAI                  Capability = "ai"
	CapabilityExtensionsOwnership Capability = "extensions.ownership"
	CapabilityShortcuts           Capability = "shortcuts"
	CapabilityShortcutsWrite      Capability = "shortcuts.write"
	// CapabilitySystem is the legacy broad name: it grants shell, notify, apps.control and the permission prompt and pane.
	CapabilitySystem           Capability = "system"
	CapabilityShell            Capability = "shell"
	CapabilityNotify           Capability = "notify"
	CapabilityAppsControl      Capability = "apps.control"
	CapabilityPlaces           Capability = "places"
	CapabilityUpdates          Capability = "updates"
	CapabilitySettingsWrite    Capability = "settings.write"
	CapabilityDictation        Capability = "dictation"
	CapabilityCamera           Capability = "camera"
	CapabilityOCR              Capability = "ocr"
	CapabilityNetwork          Capability = "network"
	CapabilitySecrets          Capability = "secrets"
	CapabilityJobs             Capability = "jobs"
	CapabilityNotes            Capability = "notes"
	CapabilityExtensions       Capability = "extensions"
	CapabilityExtensionsWrite  Capability = "extensions.write"
	CapabilityPreferences      Capability = "preferences"
	CapabilityPreferencesWrite Capability = "preferences.write"
	// CapabilityTools lets an extension list and call other extensions' AI tools. Declaring tools needs none.
	CapabilityTools Capability = "tools"
	// CapabilityMCP lets an extension call the MCP tools the user granted it (MCPTools, RequestMCPToolAccess).
	CapabilityMCP Capability = "mcp"
)

// KnownCapabilities lists every capability this host version can review.
func KnownCapabilities() []Capability {
	return []Capability{
		CapabilityDesktopApps, CapabilityDesktopMenus, CapabilityDesktopFiles, CapabilityDesktopClipboard, CapabilityWindowManagement,
		CapabilityDesktopSelection, CapabilityDesktopKeyboard,
		CapabilityClipboardHistory, CapabilityAI, CapabilityExtensionsOwnership,
		CapabilityShortcuts, CapabilityShortcutsWrite, CapabilitySystem, CapabilityShell, CapabilityNotify,
		CapabilityAppsControl, CapabilityPlaces, CapabilityUpdates,
		CapabilitySettingsWrite, CapabilityDictation, CapabilityCamera, CapabilityOCR,
		CapabilityNetwork, CapabilitySecrets, CapabilityJobs, CapabilityNotes, CapabilityExtensions, CapabilityExtensionsWrite,
		CapabilityPreferences, CapabilityPreferencesWrite, CapabilityTools, CapabilityMCP,
	}
}

// UnknownCapabilities returns declared capabilities this host does not know. They are shown as
// diagnostics and never block loading.
func (m Manifest) UnknownCapabilities() []Capability {
	known := map[Capability]bool{}
	for _, capability := range KnownCapabilities() {
		known[capability] = true
	}
	var unknown []Capability
	for _, capability := range m.Capabilities {
		if !known[capability] {
			unknown = append(unknown, capability)
		}
	}
	return unknown
}

// Validate checks the manifest shape and API compatibility. It does not reject unknown
// capability names; see UnknownCapabilities. Folder extensions may not use the reserved prefix.
func (m Manifest) Validate() error {
	if strings.HasPrefix(m.ID, reservedIDPrefix) {
		return fmt.Errorf("extension id %q uses the reserved %q prefix", m.ID, reservedIDPrefix)
	}
	if m.AIQuotaKey != "" {
		return fmt.Errorf("extension %q cannot set an AI quota key", m.ID)
	}
	if len(m.Publishes) > 0 || len(m.Reads) > 0 {
		return fmt.Errorf("extension %q cannot publish or read shared settings", m.ID)
	}
	return m.validateShape()
}

// ValidateBuiltIn checks a manifest compiled into Nevermind. It is Validate without the reserved prefix rule,
// which exists to keep folder extensions out of the built-in namespace.
// IsBuiltIn reports whether the id is in the namespace reserved for built-in extensions.
func (m Manifest) IsBuiltIn() bool {
	return IsBuiltInID(m.ID)
}

func (m Manifest) ValidateBuiltIn() error {
	if !strings.HasPrefix(m.ID, reservedIDPrefix) {
		return fmt.Errorf("built-in extension id %q must use the %q prefix", m.ID, reservedIDPrefix)
	}
	return m.validateShape()
}

func (m Manifest) validateShape() error {
	if len(m.ID) > maxExtensionIDLength || !extensionIDPattern.MatchString(m.ID) {
		return fmt.Errorf("extension id %q must be lowercase dot-separated segments such as acme.world-clock", m.ID)
	}
	if strings.TrimSpace(m.Title) == "" {
		return errors.New("extension title is required")
	}
	if err := validateCapabilityNames(m.Capabilities); err != nil {
		return err
	}
	if err := validateSettingDefinitions(m.Settings); err != nil {
		return err
	}
	if err := m.validateSharedDisplays(); err != nil {
		return err
	}
	if err := validateAITools(m.AITools); err != nil {
		return err
	}
	for id, title := range m.CommandTitles {
		if strings.TrimSpace(id) == "" {
			return errors.New("commandTitles has an empty command id")
		}
		if strings.TrimSpace(title) == "" {
			return fmt.Errorf("commandTitles.%s must not be empty", id)
		}
	}
	if err := validateConvertedFrom(m.ConvertedFrom); err != nil {
		return err
	}
	return CheckCompatibility(m.APIVersion, Current)
}

// capabilityNamePattern keeps a declared name to lowercase dotted words, so a name can never hold the comma that
// joins a saved review or pass for another name inside it.
var capabilityNamePattern = regexp.MustCompile(`^[a-z][a-z0-9.\-]*$`)

func validateCapabilityNames(capabilities []Capability) error {
	for _, capability := range capabilities {
		if !capabilityNamePattern.MatchString(string(capability)) {
			return fmt.Errorf("capability %q must be lowercase letters, digits, dots and dashes, such as desktop.apps", capability)
		}
	}
	return nil
}

// validateConvertedFrom accepts "" or the plain name of a 1.x extension source file: it ends in .ts and names no folder.
func validateConvertedFrom(name string) error {
	if name == "" {
		return nil
	}
	if !strings.HasSuffix(name, ".ts") || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return fmt.Errorf("convertedFrom %q must be the file name of a 1.x extension, such as toggle-system-theme.ts", name)
	}
	return nil
}

// IsBuiltInID reports whether an extension id is in the namespace reserved for built-in extensions.
func IsBuiltInID(id string) bool {
	return strings.HasPrefix(id, reservedIDPrefix)
}
