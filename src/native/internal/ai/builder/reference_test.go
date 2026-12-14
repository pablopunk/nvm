package builder

import (
	"fmt"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"os"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/builder/apiref"
)

// TestGeneratedReferenceMatchesTheAPI fails when the api package changed and go generate was not run, so the model's
// reference cannot drift from the typed API.
func TestGeneratedReferenceMatchesTheAPI(t *testing.T) {
	want, err := apiref.Render(os.DirFS("../../ext/api"))
	if err != nil {
		t.Fatal(err)
	}
	wantCompact, err := apiref.RenderCompact(os.DirFS("../../ext/api"))
	if err != nil {
		t.Fatal(err)
	}
	if apiReference != want || apiReferenceCompact != wantCompact {
		t.Fatal("reference_gen.go is stale: run go generate in internal/ai/builder")
	}
}

func TestReferenceNamesTheEntryPointsAndTheirContext(t *testing.T) {
	for _, want := range []string{"func SearchItems(ctx Context, query string) ([]Item, error)", "`primary`", "ActionCopyText = \"copy-text\"", "Storage"} {
		if !strings.Contains(apiReference, want) {
			t.Errorf("the reference lacks %q", want)
		}
	}
}

// maxReferenceBytes bounds the reference the model reads on every builder turn. The reference was 64 KB of text before
// the Context services were cut to signatures; this keeps it from growing back past that. It grew by about 1 KB for the
// uninstall review and the alias read of the applications built-in, and by about 1 KB more for the bundled datasets, the
// view search and the grid categories. It grew again for the files built-in's footer, Tab kind key, indexing empty state,
// file detail and index status, the API surface the builder reads. The settings views (section 37 of the extension API
// doc) and the Background Tasks jobs namespace (section 41) grew it again. The Notes built-in and the extension window
// chrome (section 44) grew it by about 1 KB more.
// The AI Chats built-in's chat and builder API, merged over the shared displays, grew it to about 61 KB. Closing the
// remaining 1.x API gaps (Self, Selection.Read) took it past that, and on-device dictation (DictationEngine,
// DeviceModel, InstallDeviceModel, RetryOn) past 62 KB. The camera list (Cameras, CameraDevice) grew it again, and the
// shortcut writes (Shortcuts.Bindable, Set, Remove and shortcuts.write) and the call a chat tool row names took it
// past 63 KB. The alias writes (Shortcuts.AddAlias, RemoveAlias) added about 60 bytes, and a setting's declared
// Choices, Min and Max 64 more. The extensions service (Extensions, ExtensionRecord and two capabilities) added about 470,
// and the Preferences service (List, Set, PreferenceRecord) about 480 more. UpdateState.ReleaseNotes added about 30.
// Extension AI tools (Manifest.AITools, AITool, AIToolClass, AIToolCall, the CallAITool and DescribeAITool entry points,
// the Tools service and the tools capability) added 1574. The settings status row (SettingRowStatus) added 30, and its doc saying it is a top-level, non-selectable row that
// is never in Also added 232, so builders do not nest it. Naming the clipboard write as external and the exact-call
// scope of a sensitive read's approval added 31. ChatTool.ApprovalToken, the host's handle of a waiting tool's question
// that replaced allowing with an empty Submit, added 100. Saying that the host no longer calls DescribeAITool, that a
// sensitive read's result is live-only and ends extension tools for the turn, and that an allow covers the tool call
// alone, added 159. ChatMessage.Private, which marks a private turn's live-only content, and saying that a tool gets
// its arguments in one normalized form and that a reload between the question and the run refuses it, added 131.
// ClipboardHistory.Copy, which puts a history item back on the clipboard through the host, added 42. ChatSpec.Draft,
// which fills a chat's composer once for the user to send, added 97. Files.Move and Files.Trash are the built-in AI's
// alone and stay out of the extension reference, so they add nothing. Job.AlwaysOn, which marks a host job such as the
// update check that cannot be disabled, added 20. The shell, notify and apps.control capabilities that split the broad
// system declaration, and the note that system grants them, added 220. Command.Arguments, CommandArgument, its types
// and LaunchContext.Arguments, the typed input of `nvm run <action-id> --arg name=value`, added 848. The app.launched
// and app.terminated triggers (AppEvent, AppEventKind, LaunchContext.AppEvents) added 673. The list context line and
// compact composer descriptions added 73. The host-owned secret-entry action of MCP servers (ActionToolServerCredential,
// ToolServerCredential and SetToolServerCredential) added 730, and its plan binding with the host-owned config editor
// (ActionToolServerConfig, ToolServerConfig and its ops) 501 more; the toolServers service is the built-in's alone and
// adds nothing. Chat files of any kind attached by path (ChatFile, ChatSpec.AttachFiles and the Files of a submit, a
// chat message and a chat action) added 372. The MCP tools extensions call (MCPTools with List, Tools and Call, its four
// payload types, the mcp capability and the host-owned request-access action RequestMCPToolAccess) added 1390. The
// host-owned OAuth sign-in actions of remote MCP servers (SignInToolServer, SetToolServerClientID and their credential
// kinds) added 340. SettingRow.ChoiceImages, a choice's picture in its row's list, added 75. Microphones by priority
// (DictationStartOptions.DeviceIDs) and reorderable lists (View.OnReorder, Invocation.ItemIDs) added 238. The root's
// widget strip (WidgetProvider, Widget, WidgetRow, Fraction) added 1780, and showing, hiding and ordering widgets 210.
// The on-device model's languages (DictationLanguage, DictationDeviceModel.Languages, DictationStartOptions.Language)
// added 130. Saying a widget fetches and shows its own data, never a card that says to open something, added 100: a
// live weather widget showed "Open for forecast" and kept the forecast behind its click. The extension's own icon
// (Manifest.Icon) added 80. Richer widget cards and their keyboard (Widget.Actions and CardActions, WidgetRow.Action,
// WidgetRing, Widget.Rings and Chart, WidgetPageRows) added 924: generated widgets had one action and a headline, so a
// list of meetings could not join one and usage stats read as text. The closed set of card types (StatCard, ListCard
// and ListItem, GaugeCard and GaugeRing, TrendCard, MediaCard, WidgetKind) with each slot's limit added 230: a live PR
// widget put a repository in a row's accessory, and nothing told it the title would be squeezed to nothing. Saying a
// refused card shows the host's card asking for an update (WidgetProvider) added 56, so a builder knows an invalid
// card is not silently kept. IndicatorInput.Compact added 19 bytes.
// Chat draft attachments and context actions added 1074 bytes.
// Scheduled triggers, schedules and notification actions added 1720 bytes.
// The AI call deadline added 27 bytes after shortening the Prepare description.
// UpdateState.RolledBackVersion added 31 bytes.
const maxReferenceBytes = 63<<10 + 1536 + 1574 + 30 + 232 + 31 + 100 + 159 + 131 + 42 + 97 + 20 + 220 + 848 + 673 + 73 + 730 + 501 + 372 + 1390 + 340 + 75 + 238 + 1780 + 210 + 130 + 100 + 80 + 924 + 230 + 56 + 19 + 1074 + 1720 + 27 + 31

func TestReferenceStaysWithinItsSizeBudget(t *testing.T) {
	if len(apiReference) > maxReferenceBytes {
		t.Fatalf("the reference is %d bytes; the budget is %d", len(apiReference), maxReferenceBytes)
	}
}

// maxCompactReferenceBytes bounds the terse reference every builder request carries. It keeps a typical turn's second
// request under the size of the request a turn used to send. It grew by about 1 KB for the uninstall review and the
// alias read of the applications built-in, which the builder reads as API surface. It grew by about 1.2 KB for the
// files built-in's preview, open-with and trash actions, its index status and the bundled datasets, the API surface the
// built-ins moved onto. The diagnostics built-in's records and report and the jobs namespace grew it again. The Notes
// built-in's list, editor and window actions grew it by about 0.8 KB more. The AI Chats built-in's chat and builder
// actions grew it to about 39 KB. The shell, notify and apps.control capabilities grew it by about 100 bytes. Command
// arguments for `nvm run` (CommandArgument and its types) added 96, and Job.AlwaysOn 14 more on top of them. The app
// launch and quit triggers (AppEvent, AppEventKind, LaunchContext.AppEvents) added 294. View.ContextLine added 19. The
// MCP server secret-entry action added 218, and the MCP server config action 138. Chat files attached by path added 106.
// The MCP tools extensions call (MCPTools.List, Tools and Call, their payloads, the mcp capability and
// RequestMCPToolAccess) added 704. The MCP server sign-in actions (SignInToolServer, SetToolServerClientID) added 113.
// SettingRow.ChoiceImages added 30. DictationStartOptions.DeviceIDs, View.OnReorder and Invocation.ItemIDs added 57.
// The widget strip added 389, and showing, hiding and ordering widgets 127. The on-device model's languages added 100.
// The extension's own icon (Manifest.Icon) added 10. Widget actions, row actions, rings and charts added 132. The
// closed set of card types and their slots (StatCard, ListCard, ListItem, GaugeCard, GaugeRing, TrendCard, MediaCard)
// added 200. IndicatorInput.Compact added 13 bytes.
// Chat draft attachments and context actions added 333 bytes.
// Scheduled triggers, schedules and notification actions added 930 bytes.
// The AI call deadline added 21 bytes.
// UpdateState.RolledBackVersion added 25 bytes.
const maxCompactReferenceBytes = 39<<10 + 100 + 96 + 14 + 294 + 19 + 218 + 138 + 106 + 704 + 113 + 30 + 57 + 389 + 127 + 100 + 10 + 132 + 200 + 13 + 333 + 930 + 21 + 25

func TestCompactReferenceStaysWithinItsSizeBudget(t *testing.T) {
	if len(apiReferenceCompact) > maxCompactReferenceBytes {
		t.Fatalf("the compact reference is %d bytes; the budget is %d", len(apiReferenceCompact), maxCompactReferenceBytes)
	}
}

func TestInstructionsCarryTheCompactReference(t *testing.T) {
	if !strings.HasSuffix(instructionsText, apiReferenceCompact) {
		t.Fatal("the instructions do not end with the compact reference")
	}
}

func TestInstructionsNameTheCurrentAPIVersion(t *testing.T) {
	if !strings.Contains(instructionsText, fmt.Sprintf(`"apiVersion":%q`, api.Current.String())) || strings.Contains(instructionsText, "API_VERSION") {
		t.Fatal("the instructions do not carry the API version")
	}
}
