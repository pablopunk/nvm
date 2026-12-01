package api

import "encoding/json"

// AIToolClass says what a call of an AI tool can do, and with it whether Nevermind's AI asks the user before it runs.
// The host raises a declared class to its floor: a folder extension's tools are at least AIToolSensitiveRead, and so are
// the tools of an extension that declares clipboard.history or secrets. The results of those tools are private data
// whatever their class. Once a chat turn reads private data, no extension tool runs for the rest of that turn.
type AIToolClass string

const (
	// AIToolRead reads the extension's own data. It runs without asking.
	AIToolRead AIToolClass = "read"
	// AIToolWrite adds or changes data and is easily undone. It runs without asking, and the chat shows a row.
	AIToolWrite AIToolClass = "write"
	// AIToolSensitiveRead reads data that may hold secrets. The user is asked once per chat turn for each exact call.
	// Its result is private data: the turn is private from then on, so no extension tool runs for the rest of it, and
	// what the turn produces reaches the model in that turn only while the chat keeps stubs.
	AIToolSensitiveRead AIToolClass = "sensitive-read"
	// AIToolDestructive removes data. The user is asked every time.
	AIToolDestructive AIToolClass = "destructive"
	// AIToolExternal acts outside Nevermind's data, such as running a command or writing the clipboard. The user is asked
	// every time.
	AIToolExternal AIToolClass = "external"
	// AIToolSetting changes how Nevermind behaves everywhere. The user is asked every time.
	AIToolSetting AIToolClass = "setting"
)

// AITool declares one tool Nevermind's AI may call: Manifest.AITools lists them, CallAITool runs them. Name is lowercase
// words joined by "-", unique in the extension. InputSchema is the JSON Schema of the arguments, an object; none takes none.
type AITool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
	Class       AIToolClass     `json:"class"`
}

// AIToolCall is one call of a declared tool. Args is a JSON object that fits the tool's InputSchema; the host checked its
// required and known properties.
type AIToolCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

// AIToolHandler runs the tools the manifest declares. The result is encoded as JSON for the AI. The extension receives
// the arguments only here, after the host authorized the call, in the one normalized form the user was asked about;
// arguments with a key twice, or with keys that differ only by case, never reach it. A call of a class that asks runs
// once per answer of the user to the host's question; that answer covers the call alone, so a service call of the tool
// that asks the user, such as a delete, asks again. A reload the host makes between the question and the run refuses
// the call. The host does not guard the extension's source files: local extensions are trusted code, so a change on disk
// is outside what an answer binds (see docs/extension-trust-model.md).
type AIToolHandler interface {
	CallAITool(ctx Context, call AIToolCall) (any, error)
}

// AIToolDescriber is kept so that extensions written for it still load. The host no longer calls it: an approval
// question is built by the host from the declaration and the arguments, and no extension code runs before the user
// allows a call.
type AIToolDescriber interface {
	DescribeAITool(ctx Context, call AIToolCall) (string, error)
}

// AIToolRecord is one tool of an enabled extension, with the class the host enforces.
type AIToolRecord struct {
	ExtensionID    string          `json:"extensionId"`
	ExtensionTitle string          `json:"extensionTitle"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	InputSchema    json.RawMessage `json:"inputSchema,omitempty"`
	Class          AIToolClass     `json:"class"`
	// Revision names the extension's source as loaded and Generation that load: a reload makes a new one even for the
	// same source. The host binds an approval to both; they never reach an extension.
	Revision   string `json:"-"`
	Generation uint64 `json:"-"`
	// Private marks a tool whose results the host treats as private data whatever its class: a tool of a folder
	// extension, or of one that declares clipboard.history or secrets. It never reaches an extension.
	Private bool `json:"-"`
}

// Tools lists and calls the AI tools of enabled extensions. It needs the tools capability; Call needs a palette action
// and asks the user first when the tool's class asks.
type Tools interface {
	// List matches every word of query against the tool and its extension; "" lists all.
	List(query string) []AIToolRecord
	// Call returns the tool's result decoded from JSON. args is encoded as the JSON object the tool's InputSchema describes.
	Call(extensionID, tool string, args any) (any, error)
}
