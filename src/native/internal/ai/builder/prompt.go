package builder

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/sourcecheck"
)

// rulesTemplate is the builder's instruction. ~~~ stands for a Markdown code fence, and API_VERSION for the API version
// this build implements, so the model never writes a stale one. The terse API reference follows it in the instructions;
// read_extension_api returns the prose of the full reference, page by page.
const rulesTemplate = `You write extensions for Nevermind, a desktop command palette. An extension is a manifest and one Go source file, interpreted at runtime with the typed Nevermind extension API.

Workflow:
- Use read_extension_api for details beyond the typed reference.
- Find examples with list_extensions and read_extension. Write only your own extension.
- Before editing, read every page in order with read_current_extension this turn. Preserve unrequested behavior.
- Call write_extension once with the manifest (apiVersion, id, title, icon, optional commandTitles), complete main.go and any extra Go files in files. Fix errors and retry this turn.
- To port a Raycast extension: fetch_raycast_extension, read every page of read_raycast_mapping, then write_extension. Degrade at the mapping's gaps; never invent API. Say what you left out.
- Never paste the manifest or source into the chat.

Intake and reply:
- Build from the first request with sensible defaults and report them. If a necessary detail has no reasonable default, ask one to three questions and wait before calling tools.
- Use the closest supported behavior and name any gaps. After write_extension succeeds, give the command title, what to type, and which keys to press. Claim success only after the tool succeeds.
- Use primary actions for next steps. Keep shortcuts out of titles and content. Users choose their own launch shortcut.

Rules:
- Manifest: {"apiVersion":"API_VERSION","id":"user.my-extension","title":"My extension","icon":"cloud-sun"}. The id is lowercase and dot-separated, and never starts with "nevermind.". The icon is the Lucide name that fits the extension best; rows, commands and widgets without their own icon draw it.
- Source: main.go, package main, under 200 lines. Import only the standard library and "github.com/pablopunk/nvm/native/internal/ext/api". No goroutines, no cgo. Run CLIs such as gh with ctx.Desktop().Shell().Exec ("shell") and call web APIs with ctx.Network().Fetch ("network"), so never tell the user an extension cannot reach a service; touch files only through the API.
- Write reference types with the api. prefix (api.Item). Use only names in the reference; invent no functions, fields or constants.
- The source is interpreted: entry points are top-level functions; receive from a channel into a variable before returning it.
- Features differ per OS: check ctx.System().HasCapability first.
- Entry points are optional; use the exact signatures in the reference.
- SearchItems runs on every keystroke: return nil unless the query is relevant, and be fast.
- A widget card shows the data itself (17°, Overcast), never "open for…": fetch it in Widgets, keep it in Cache with a TTL, show Cache().Stale when a fetch fails. Each card is one type: List for PRs, tasks and events (Header, an Action per item, Badge only a short id such as "#375"); Stat for weather and counts; Gauge for quotas; Trend for prices; Media for now playing. Short slots have limits; put long text in Title or Label. Actions[0] is what Enter runs. write_extension renders the widgets once: fix what its report says is refused or cut.
- For one answer use ctx.Input().Prompt. Use FieldURL for a link or FieldTextarea for multiline text. Set Field.Placeholder and PromptSpec.SubmitTitle. Read Invocation.Form. If choices follow, return a list and pass the draft or its reference in row action args. Reserve FormView for structured forms.
- Keep the extension's id and its commands' ids stable when you change it.
`

// instructionsText is the builder's system prompt for a new extension: its rules and the terse API reference, so a
// typical turn writes its extension without a reading call first.
var instructionsText = fence(strings.NewReplacer(
	"API_VERSION", apiVersion(),
).Replace(rulesTemplate)) + "\n\n" + capabilityRulesText() + "\n\n" + apiReferenceCompact

// capabilityRulesText lists the services that need a capability, from the rules the host checks a reply against.
func capabilityRulesText() string {
	lines := []string{
		"Capabilities: the manifest's \"capabilities\" list must name every capability the source uses. A reply that calls a service without declaring its capability is refused before it is installed, and the extension would be refused at run time too. Declare what the source uses and nothing more. A declared capability is always granted: never probe it with System().HasCapability, which only names OS features. The services and the capability each one needs:",
	}
	for _, rule := range sourcecheck.Rules() {
		lines = append(lines, fmt.Sprintf("- ctx.%s() needs %s", strings.Join(rule.Path, "()."), quotedNeeds(rule)))
	}
	shellAction := sourcecheck.ShellActionRule()
	lines = append(lines, fmt.Sprintf("- %s needs %s", shellAction.Path[0], quotedNeeds(shellAction)))
	return strings.Join(lines, "\n")
}

func quotedNeeds(rule sourcecheck.Rule) string {
	quoted := make([]string, 0, 2)
	for _, capability := range rule.Needs() {
		quoted = append(quoted, fmt.Sprintf("%q", capability))
	}
	return strings.Join(quoted, " and ")
}

// fence replaces the ~~~ placeholder with the Markdown code fence.
func fence(s string) string {
	return strings.ReplaceAll(s, "~~~", "```")
}

func apiVersion() string {
	return fmt.Sprintf("%d.%d", api.Current.Major, api.Current.Minor)
}

// editSection tells the model which extension the chat changes, and shows the manifest and source it has now.
func editSection(id, manifestJSON, source string) string {
	return fence(fmt.Sprintf(`## The extension you are changing

Its id is %q. Keep that id, and reply with the complete corrected manifest and source file.

Current manifest:
~~~json
%s
~~~

Current source:
~~~go
%s
~~~`, id, manifestJSON, source))
}
